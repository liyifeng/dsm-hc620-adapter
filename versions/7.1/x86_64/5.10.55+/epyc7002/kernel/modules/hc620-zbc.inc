// SPDX-License-Identifier: GPL-2.0
/* Included in the private sd driver to access its scsi_disk instance. */

#define HC620_ZONE_REPORT_BYTES (128U * 1024)
#define HC620_ZONE_ENTRY_BYTES 64U
#define HC620_ZONE_HEADER_BYTES 64U

bool hc620_is_raw_disk(struct block_device *bdev)
{
	return bdev && !bdev_is_partition(bdev) && bdev->bd_disk->fops == &sd_fops;
}
EXPORT_SYMBOL_GPL(hc620_is_raw_disk);

int hc620_report_zones(struct block_device *bdev, sector_t sector,
		       unsigned int max_zones, report_zones_cb report, void *data)
{
	struct scsi_device *sdev;
	unsigned int allocation, entries, count = 0;
	sector_t capacity;
	u8 *buf;
	int ret = 0;

	if (!hc620_is_raw_disk(bdev))
		return -ENODEV;
	sdev = scsi_disk(bdev->bd_disk)->device;
	capacity = get_capacity(bdev->bd_disk);
	allocation = min(queue_max_hw_sectors(sdev->request_queue),
			 HC620_ZONE_REPORT_BYTES >> SECTOR_SHIFT) << SECTOR_SHIFT;
	if (allocation < SECTOR_SIZE)
		return -EINVAL;

	entries = (allocation - HC620_ZONE_HEADER_BYTES) / HC620_ZONE_ENTRY_BYTES;
	buf = kmalloc(allocation, GFP_NOIO);
	if (!buf)
		return -ENOMEM;

	while (sector < capacity && count < max_zones) {
		u8 cdb[16] = { ZBC_IN, ZI_REPORT_ZONES };
		unsigned int available, i, transferred;
		int residual = 0;

		put_unaligned_be64(sector >> (ilog2(sdev->sector_size) - SECTOR_SHIFT), &cdb[2]);
		put_unaligned_be32(allocation, &cdb[10]);
		cdb[14] = 0x80; /* PARTIAL report */
		ret = scsi_execute_req(sdev, cdb, DMA_FROM_DEVICE, buf, allocation,
				       NULL, SD_TIMEOUT, SD_MAX_RETRIES, &residual);
		if (ret || residual < 0 || residual > allocation - HC620_ZONE_HEADER_BYTES) {
			ret = -EIO;
			goto out;
		}

		transferred = allocation - residual;
		available = min3(entries, get_unaligned_be32(buf) / HC620_ZONE_ENTRY_BYTES,
				 (transferred - HC620_ZONE_HEADER_BYTES) / HC620_ZONE_ENTRY_BYTES);
		if (!available) {
			ret = -EIO;
			goto out;
		}

		for (i = 0; i < available && count < max_zones; i++) {
			const u8 *entry = buf + HC620_ZONE_HEADER_BYTES + i * HC620_ZONE_ENTRY_BYTES;
			struct blk_zone zone = {
				.type = entry[0] & 0x0f,
				.cond = entry[1] >> 4,
				.len = logical_to_sectors(sdev, get_unaligned_be64(entry + 8)),
				.start = logical_to_sectors(sdev, get_unaligned_be64(entry + 16)),
				.reset = entry[1] & 1,
				.non_seq = !!(entry[1] & 2),
			};

			if (zone.start > sector || !zone.len ||
			    zone.start > capacity || zone.len > capacity - zone.start ||
			    zone.start + zone.len <= sector) {
				ret = -EIO;
				goto out;
			}

			zone.capacity = zone.len;
			switch (zone.cond) {
			case BLK_ZONE_COND_FULL:
				zone.wp = zone.start + zone.len;
				break;
			case BLK_ZONE_COND_EMPTY:
			case BLK_ZONE_COND_OFFLINE:
			case BLK_ZONE_COND_READONLY:
			case BLK_ZONE_COND_NOT_WP:
				zone.wp = zone.start;
				break;
			default:
				zone.wp = logical_to_sectors(sdev, get_unaligned_be64(entry + 24));
				if (zone.wp < zone.start || zone.wp > zone.start + zone.len) {
					ret = -EIO;
					goto out;
				}
			}
			ret = report(&zone, count, data);
			if (ret)
				goto out;

			sector = zone.start + zone.len;
			count++;
		}
	}
	ret = count;
out:
	kfree(buf);
	return ret;
}
EXPORT_SYMBOL_GPL(hc620_report_zones);

static int capture_zone_size(struct blk_zone *zone, unsigned int index, void *data)
{
	sector_t *size = data;

	*size = zone->len;
	return 0;
}

int hc620_zone_geometry(struct block_device *bdev, sector_t *zone_sectors,
			unsigned int *nr_zones)
{
	sector_t size = 0;
	int ret = hc620_report_zones(bdev, 0, 1, capture_zone_size, &size);

	if (ret < 0)
		return ret;
	if (ret != 1 || !size || size & (size - 1))
		return -EINVAL;

	*zone_sectors = size;
	*nr_zones = DIV_ROUND_UP_SECTOR_T(get_capacity(bdev->bd_disk), size);
	return 0;
}
EXPORT_SYMBOL_GPL(hc620_zone_geometry);

int hc620_reset_zone(struct block_device *bdev, sector_t start, sector_t length)
{
	u8 cdb[16] = { ZBC_OUT, ZO_RESET_WRITE_POINTER };
	struct scsi_device *sdev;
	sector_t size;
	unsigned int zones;
	int ret;

	if (!hc620_is_raw_disk(bdev))
		return -ENODEV;
	if (bdev_read_only(bdev))
		return -EROFS;

	ret = hc620_zone_geometry(bdev, &size, &zones);
	if (ret)
		return ret;

	if (length != size || (start & (size - 1)) ||
	    start >= get_capacity(bdev->bd_disk) ||
	    length > get_capacity(bdev->bd_disk) - start)
		return -EINVAL;

	sdev = scsi_disk(bdev->bd_disk)->device;
	put_unaligned_be64(start >> (ilog2(sdev->sector_size) - SECTOR_SHIFT), &cdb[2]);
	ret = scsi_execute_req(sdev, cdb, DMA_NONE, NULL, 0, NULL,
			       SD_TIMEOUT, SD_MAX_RETRIES, NULL);
	return ret ? -EIO : 0;
}
EXPORT_SYMBOL_GPL(hc620_reset_zone);
