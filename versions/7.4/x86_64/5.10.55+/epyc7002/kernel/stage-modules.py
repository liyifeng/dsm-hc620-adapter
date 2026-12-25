#!/usr/bin/env python3
"""Stage HC620 modules from the Synology DSM 90080 epyc7002 kernel source."""
import argparse
import re
from pathlib import Path
from shutil import copyfile


def replace(source, old, new):
    if source.count(old) != 1:
        raise ValueError(f"unexpected source for {old!r}")
    return source.replace(old, new, 1)


def span(source, start, end, body):
    a = source.index(start)
    b = source.index(end, a)
    return source[:a] + body + source[b:]


def stage_sd(kernel, output, assets):
    source = (kernel / "drivers/scsi/sd.c").read_text()
    source = re.sub(r"^(?:EXPORT_SYMBOL(?:_GPL)?|MODULE_ALIAS_\w+)\(.*?\);\n", "", source, flags=re.M)
    source = replace(source, '#include "sd.h"', '#include "sd.h"\n#include "hc620-zbc.h"')
    source = replace(source, '.name\t\t= "scsi_disk",', '.name\t\t= "hc620_disk",')
    source = replace(source, '.name\t\t= "sd",', '.name\t\t= "hc620_sd",')
    source = replace(source, '.probe_type\t= PROBE_PREFER_ASYNCHRONOUS,', '.probe_type\t= PROBE_FORCE_SYNCHRONOUS,')
    source = replace(source, '\t.ioctl\t\t\t= sd_ioctl,\n', '')
    source = replace(source, '\t.compat_ioctl\t\t= sd_compat_ioctl,\n', '')
    source = replace(source, 'static int sd_probe(struct device *dev)\n{', '''
static int hc620_major;
static bool writable;
module_param(writable, bool, 0400);
MODULE_PARM_DESC(writable, "Permit writes from the HC620 dm-zoned mapping");

static int sd_probe(struct device *dev)
{''')
    # Check identity before calling the SCSI power management functions.
    probe = source.index('static int sd_probe(struct device *dev)\n{')
    before_probe, source = source[:probe], source[probe:]
    source = span(source, '\n#ifdef CONFIG_SYNO_MULTIPATH_RENAME_SAS_EXP_DISK_NAME',
                  '\tSCSI_LOG_HLQUEUE(3, sdev_printk(KERN_INFO, sdp,', '''
	if (sdp->type != TYPE_ZBC ||
	    strncmp(sdp->vendor, "HGST    ", 8) ||
	    strncmp(sdp->model, "HSH721414ALE6M4 ", 16))
		return -ENODEV;

	scsi_autopm_get_device(sdp);
''')
    source = span(source, '#if defined(CONFIG_SYNO_PORT_MAPPING_V2)\n\terror = syno_sd_format_disk_name(sdp, sdkp, gd);',
                  '#ifdef CONFIG_SYNO_SCSI_DEVICE_IDLE_TIME', '''
	snprintf(gd->disk_name, DISK_NAME_LEN, "hc620_%d", index);

''')
    source = span(source, '#ifdef CONFIG_SYNO_MULTIPATH_RENAME_SAS_EXP_DISK_NAME\n\tif (1 == gIsMultipathModel && !blMPSASInternalDevice)',
                  '\tdevice_initialize(&sdkp->dev);', '')
    source = replace(source, '\tgd->major = sd_major((index & 0xf0) >> 4);\n\tgd->first_minor = ((index & 0xf) << 4) | (index & 0xfff00);',
                     '\tgd->major = hc620_major;\n\tgd->first_minor = index * SD_MINORS;')
    source = span(source, '#ifdef CONFIG_SYNO_BLK_DEV_GENDISK_OPERATIONS\n\tgd->syno_ops',
                  '\t/* defaults, until the device tells us otherwise */', '')
    source = replace(source, '\tgd->flags = GENHD_FL_EXT_DEVT;', '\tgd->flags = GENHD_FL_NO_PART_SCAN;')
    source = replace(source, '\tsdp->sector_size = 512;', '\tsdp->no_write_same = 1;\n\tsdp->sector_size = 512;')
    source = source.replace('#ifdef CONFIG_SYNO_PORT_MAPPING_V2\n\tsyno_ida_free(sdkp);\n#endif /* CONFIG_SYNO_PORT_MAPPING_V2 */\n', '')
    source = replace(source, '\tdev_t devt;\n\n\tsdkp = dev_get_drvdata(dev);\n\tdevt = disk_devt(sdkp->disk);',
                     '\n\tsdkp = dev_get_drvdata(dev);')
    source = span(source, '#if defined(CONFIG_SYNO_PCI_EUNIT_SUPPORT) || defined(CONFIG_SYNO_USB_EUNIT_CONTROL)\n\tif (NULL != sdkp->device',
                  '\tasync_synchronize_full_domain(&scsi_sd_pm_domain);', '')
    source = replace(source, '\tblk_register_region(devt, SD_MINORS, NULL,\n\t\t\t    sd_default_probe, NULL, NULL);\n\n', '')


    source = span(source, '\tint majors = 0, i, err;\n', '\terr = class_register(&sd_disk_class);', '''
	int err;

	hc620_major = register_blkdev(0, "hc620_sd");
	if (hc620_major < 0)
		return hc620_major;

''')
    source = replace(source, 'kmem_cache_create("sd_ext_cdb",', 'kmem_cache_create("hc620_ext_cdb",')
    source = replace(source, '\tfor (i = 0; i < SD_MAJORS; i++)\n\t\tunregister_blkdev(sd_major(i), "sd");',
                     '\tunregister_blkdev(hc620_major, "hc620_sd");')
    source = replace(source, '\tint i;\n\n\tSCSI_LOG_HLQUEUE(3, printk("exit_sd:',
                     '\tSCSI_LOG_HLQUEUE(3, printk("exit_sd:')
    source = replace(source, '\tfor (i = 0; i < SD_MAJORS; i++) {\n\t\tblk_unregister_region(sd_major(i), SD_MINORS);\n\t\tunregister_blkdev(sd_major(i), "sd");\n\t}',
                     '\tunregister_blkdev(hc620_major, "hc620_sd");')
    source = before_probe + source
    source = replace(source, '\t\tblk_queue_set_zoned(sdkp->disk, BLK_ZONED_HM);',
                     '\t\t/* The private dm target enforces zone semantics. */\n\t\tblk_queue_set_zoned(sdkp->disk, BLK_ZONED_NONE);')
    source = replace(source, 'static DEFINE_IDA(sd_index_ida);',
                     'static DEFINE_IDA(sd_index_ida);\nstatic bool writable;')
    source = replace(source, '\nstatic bool writable;\nmodule_param(writable',
                     '\nmodule_param(writable')
    source = replace(source, '\tset_disk_ro(sdkp->disk, 0);', '\tset_disk_ro(sdkp->disk, !writable);')
    source = replace(source, '\t\tset_disk_ro(sdkp->disk, sdkp->write_prot);',
                     '\t\tset_disk_ro(sdkp->disk, !writable || sdkp->write_prot);')
    source = replace(source, 'module_exit(exit_sd);', 'module_exit(exit_sd);\n\n#include "hc620-zbc.inc"')
    (output / "hc620-sd-main.c").write_text(source)
    for name in ("sd.h", "sd_dif.c", "scsi_priv.h", "scsi_logging.h"):
        copyfile(kernel / "drivers/scsi" / name, output / name)
    for name in ("hc620-zbc.h", "hc620-zbc.inc"):
        copyfile(assets / name, output / name)


def stage_dm(kernel, output):
    md = kernel / "drivers/md"
    header = (md / "dm-zoned.h").read_text()
    header = replace(header, "unsigned int chunk, int op);",
                     "unsigned int chunk, int op, bool prefer_seq);")
    (output / "dm-zoned.h").write_text(header)
    source = (md / "dm-zoned-reclaim.c").read_text()
    source = replace(source, '#include <linux/module.h>',
                     '#include <linux/module.h>\n#include <linux/vmalloc.h>')
    source = replace(source, '\tstruct dm_kcopyd_client\t*kc;',
                     '\tstruct dm_kcopyd_client\t*kc;\n'
                     '\tstruct dm_io_client\t*batch_io;\n'
                     '\tvoid\t\t\t*batch_buffer;')
    source = replace(source, """/*
 * Copy valid blocks of src_zone into dst_zone.
 */""", """#define DMZ_RECLAIM_BATCH_BYTES (8U * 1024 * 1024)

/*
 * Read ahead within the source zone so the head can remain on the
 * destination for several writes. Each write must complete before the
 * next write to this sequential zone is submitted.
 */
static int dmz_reclaim_copy_batch(struct dmz_reclaim *zrc,
				  struct dm_io_region *src,
				  const struct dm_io_region *dst,
				  sector_t write_sectors)
{
	struct dm_io_request io = {
		.bi_op = REQ_OP_READ,
		.mem.type = DM_IO_VMA,
		.mem.ptr.vma = zrc->batch_buffer,
		.client = zrc->batch_io,
	};
	struct dm_io_region part = *dst;
	sector_t copied = 0;
	int ret;

	ret = dm_io(&io, 1, src, NULL);
	if (ret)
		return ret;

	io.bi_op = REQ_OP_WRITE;
	while (copied < dst->count) {
		part.sector = dst->sector + copied;
		part.count = min(dst->count - copied, write_sectors);
		io.mem.ptr.vma = (char *)zrc->batch_buffer + (copied << SECTOR_SHIFT);
		ret = dm_io(&io, 1, &part, NULL);
		if (ret)
			return ret;
		copied += part.count;
	}
	return 0;
}

/*
 * Copy valid blocks of src_zone into dst_zone.
 */""")
    source = span(source, '\tret = blkdev_issue_zeroout(dev->bdev,',
                  '\n\tif (ret) {', """\tret = 0;
	while (zone->wp_block < block) {
		unsigned int count = min_t(sector_t, block - zone->wp_block,
					   (128 * 1024) >> DMZ_BLOCK_SHIFT);

		ret = blkdev_issue_zeroout(dev->bdev,
					   dmz_start_sect(zmd, zone) + dmz_blk2sect(zone->wp_block),
					   dmz_blk2sect(count), GFP_NOIO, BLKDEV_ZERO_NOUNMAP);
		if (ret) {
			set_bit(DMZ_SEQ_WRITE_ERR, &zone->flags);
			break;
		}
		zone->wp_block += count;
	}""")
    source = replace(source, """	while (block < end_block) {
		if (src_zone""", """	while (block < end_block) {
		sector_t serial_sectors = 0;
		bool batch = false;

		if (src_zone""")
    source = replace(source, """		if (dmz_is_seq(dst_zone)) {
			ret = dmz_reclaim_align_wp(zrc, dst_zone, block);""",
                     """		if (dmz_is_seq(dst_zone)) {
			struct request_queue *queue = bdev_get_queue(dst_zone->dev->bdev);
			unsigned int max_sectors = min_t(unsigned int,
				queue_max_sectors(queue),
				queue_max_segments(queue) * (PAGE_SIZE >> SECTOR_SHIFT));

			/*
			 * Match the minimum kcopyd subjob size and the raw
			 * queue limits so this write fits in a single request.
			 * The raw disk has no zone write lock in this kernel.
			 */
			max_sectors = min(max_sectors, (512U * 1024) >> SECTOR_SHIFT);
			serial_sectors = round_down(max_sectors, DMZ_BLOCK_SECTORS);
			if (!serial_sectors)
				return -EIO;
			/* Keep the existing throttled copy path while cache is available. */
			batch = zrc->batch_io && zrc->kc_throttle.throttle == 100;
			nr_blocks = min(nr_blocks, batch ?
				(sector_t)(DMZ_RECLAIM_BATCH_BYTES >> DMZ_BLOCK_SHIFT) :
				dmz_sect2blk(serial_sectors));
			ret = dmz_reclaim_align_wp(zrc, dst_zone, block);""")
    source = span(source, '\t\t/* Copy the valid region */', '\n\t\tblock += nr_blocks;',
                  """		if (batch) {
			ret = dmz_reclaim_copy_batch(zrc, &src, &dst, serial_sectors);
		} else {
			set_bit(DMZ_RECLAIM_KCOPY, &zrc->flags);
			dm_kcopyd_copy(zrc->kc, &src, 1, &dst, flags,
				       dmz_reclaim_kcopy_end, zrc);
			wait_on_bit_io(&zrc->flags, DMZ_RECLAIM_KCOPY,
				       TASK_UNINTERRUPTIBLE);
			ret = zrc->kc_err;
		}
		if (ret) {
			if (dmz_is_seq(dst_zone))
				set_bit(DMZ_SEQ_WRITE_ERR, &dst_zone->flags);
			return ret;
		}
""")
    source = replace(source, """	*reclaim = zrc;
	queue_delayed_work""", """	/* Optional batching leaves the ordered single-copy path available. */
	zrc->batch_buffer = vmalloc(DMZ_RECLAIM_BATCH_BYTES);
	if (zrc->batch_buffer) {
		zrc->batch_io = dm_io_client_create();
		if (IS_ERR(zrc->batch_io)) {
			vfree(zrc->batch_buffer);
			zrc->batch_buffer = NULL;
			zrc->batch_io = NULL;
		}
	}

	*reclaim = zrc;
	queue_delayed_work""")
    source = replace(source, """	destroy_workqueue(zrc->wq);
	dm_kcopyd_client_destroy(zrc->kc);""", """	destroy_workqueue(zrc->wq);
	if (zrc->batch_io)
		dm_io_client_destroy(zrc->batch_io);
	vfree(zrc->batch_buffer);
	dm_kcopyd_client_destroy(zrc->kc);""")
    (output / "dm-zoned-reclaim.c").write_text(source)
    source = (md / "dm-zoned-metadata.c").read_text()
    source = replace(source, '#include "dm-zoned.h"', '#include "dm-zoned.h"\n#include "hc620-zbc.h"')
    source = source.replace("blkdev_report_zones(", "hc620_report_zones(").replace("BLK_ALL_ZONES", "UINT_MAX")
    source = replace(source, '''blkdev_zone_mgmt(dev->bdev, REQ_OP_ZONE_RESET,
				       dmz_start_sect(zmd, zone),
				       zmd->zone_nr_sectors, GFP_NOIO)''',
                     '''hc620_reset_zone(dev->bdev, dmz_start_sect(zmd, zone),
				       zmd->zone_nr_sectors)''')
    source = replace(source, 'if (bdev_zoned_model(dev->bdev) == BLK_ZONED_NONE)', 'if (!hc620_is_raw_disk(dev->bdev))')
    source = replace(source, 'bdev_zoned_model(dev->bdev) == BLK_ZONED_HA ?\n\t\t\t     "aware" : "managed"', '"managed"')
    source = replace(source, """			atomic_dec(&zmd->nr_reserved_seq_zones);
		}
		return zone;""", """			atomic_dec(&zmd->nr_reserved_seq_zones);
			if (dmz_reset_zone(zmd, zone)) {
				set_bit(DMZ_OFFLINE, &zone->flags);
				goto again;
			}
		}
		return zone;""")
    source = replace(source, """	if (dmz_is_meta(zone)) {
		dmz_zmd_warn(zmd, "Zone %u has metadata", zone->id);
		zone = NULL;
		goto again;
	}
	return zone;""", """	if (dmz_is_meta(zone)) {
		dmz_zmd_warn(zmd, "Zone %u has metadata", zone->id);
		zone = NULL;
		goto again;
	}
	/* An interrupted reclaim can leave data in an unmapped zone. */
	if (dmz_is_seq(zone) && dmz_reset_zone(zmd, zone)) {
		set_bit(DMZ_OFFLINE, &zone->flags);
		goto again;
	}
	return zone;""")
    source = replace(source, """	if (dmz_is_seq(zone))
		dmz_reset_zone(zmd, zone);""", """	if (dmz_is_seq(zone) && dmz_reset_zone(zmd, zone)) {
		set_bit(DMZ_OFFLINE, &zone->flags);
		return;
	}""")
    source = replace(source, "unsigned int chunk, int op)\n{",
                     "unsigned int chunk, int op, bool prefer_seq)\n{")
    source = replace(source, """		/* Allocate a random zone */
		dzone = dmz_alloc_zone(zmd, 0, alloc_flags);""",
                     """		/*
		 * A large write at the start of an unmapped chunk can
		 * start at an empty sequential zone's write pointer.
		 * Keep reserved reclaim zones out of foreground allocation.
		 */
		if (prefer_seq)
			dzone = dmz_alloc_zone(zmd, 0, DMZ_ALLOC_SEQ);
		if (!dzone)
			dzone = dmz_alloc_zone(zmd, 0, alloc_flags);""")
    source = replace(source, """		/* Repair write pointer if the sequential dzone has error */""",
                     """		/*
		 * Older targets could leave empty mappings after discard.
		 * Reuse only an empty chunk with no outstanding I/O and
		 * no buffered data.
		 */
		if (prefer_seq && !dmz_is_active(dzone) &&
		    !dmz_in_reclaim(dzone) && !dzone->bzone &&
		    !dmz_weight(dzone)) {
			dmz_unmap_zone(zmd, dzone);
			dmz_free_zone(zmd, dzone);
			dzone = NULL;
			goto again;
		}

		/* Repair write pointer if the sequential dzone has error */""")
    (output / "dm-zoned-metadata.c").write_text(source)

    source = (md / "dm-zoned-target.c").read_text()
    source = replace(source, '#include "dm-zoned.h"', '#include "dm-zoned.h"\n#include "hc620-zbc.h"')
    source = span(source, '\tif (bdev_zoned_model(bdev) == BLK_ZONED_NONE) {',
                  '\tdev->bdev = bdev;', '''
	if (nr_devs != 1 || !hc620_is_raw_disk(bdev)) {
		ti->error = "Expected one HC620 block device";
		goto err;
	}
	dev = &dmz->dev[idx];
''')
    source = span(source, 'static int dmz_fixup_devices(struct dm_target *ti)\n{',
                  '\nstatic int dmz_ctr(', '''static int dmz_fixup_devices(struct dm_target *ti)
{
	struct dmz_target *dmz = ti->private;
	struct dmz_dev *dev = &dmz->dev[0];
	int ret;

	ret = hc620_zone_geometry(dev->bdev, &dev->zone_nr_sectors, &dev->nr_zones);
	if (ret)
		ti->error = "Cannot get HC620 zone geometry";
	return ret;
}
''')
    source = replace(source, '\tclone->bi_end_io = dmz_clone_endio;', '''
	/*
	 * This kernel does not arbitrate writes to a zone. Complete each
	 * sequential BIO before processing another write for the same chunk.
	 */
	if (bio_op(bio) == REQ_OP_WRITE && dmz_is_seq(zone)) {
		unsigned int size = clone->bi_iter.bi_size;
		const unsigned int max_sectors = (128 * 1024) >> SECTOR_SHIFT;
		int ret = 0;

		while (bio_sectors(clone) > max_sectors) {
			struct bio *part = bio_split(clone, max_sectors, GFP_NOIO,
						     &dmz->bio_set);
			if (!part) {
				ret = -ENOMEM;
				break;
			}
			ret = submit_bio_wait(part);
			bio_put(part);
			if (ret)
				break;
		}
		if (!ret)
			ret = submit_bio_wait(clone);
		bio_put(clone);
		if (ret)
			return ret;
		bio_advance(bio, size);
		zone->wp_block += nr_blocks;
		return 0;
	}

	clone->bi_end_io = dmz_clone_endio;''')
    source = replace(source, '\n\tif (bio_op(bio) == REQ_OP_WRITE && dmz_is_seq(zone))\n\t\tzone->wp_block += nr_blocks;\n', '')
    source = replace(source, '#define DMZ_FLUSH_PERIOD', """static bool prefer_sequential = true;
module_param(prefer_sequential, bool, 0644);
MODULE_PARM_DESC(prefer_sequential, "Allocate empty zones for aligned large writes");

#define DMZ_FLUSH_PERIOD""")
    source = replace(source, '\tstruct bio_set\t\tbio_set;',
                     '\tstruct bio_set\t\tbio_set;\n\tatomic64_t\t\tdirect_sectors;')
    source = replace(source, """	zone = dmz_get_chunk_mapping(zmd, dmz_bio_chunk(zmd, bio),
				     bio_op(bio));""", """	zone = dmz_get_chunk_mapping(zmd, dmz_bio_chunk(zmd, bio),
				     bio_op(bio),
				     READ_ONCE(prefer_sequential) &&
				     bio_op(bio) == REQ_OP_WRITE &&
				     bio->bi_iter.bi_size >= 128 * 1024 &&
				     !dmz_chunk_block(zmd, dmz_bio_block(bio)));""")
    source = replace(source, """	if (zone) {
		dmz_activate_zone(zone);
		bioctx->zone = zone;
		dmz_reclaim_bio_acc(zone->dev->reclaim);
	}""", """	if (zone) {
		/*
		 * Only read and write can submit cloned BIOs. A discard
		 * must release the last active reference in put_mapping
		 * to unmap a chunk whose valid blocks are all gone.
		 */
		if (bio_op(bio) == REQ_OP_READ || bio_op(bio) == REQ_OP_WRITE) {
			dmz_activate_zone(zone);
			bioctx->zone = zone;
		}
		dmz_reclaim_bio_acc(zone->dev->reclaim);
	}""")
    source = replace(source, """	if (ret == 0 && bzone)
		ret = dmz_invalidate_blocks(zmd, bzone, chunk_block, nr_blocks);

	return ret;""", """	if (ret == 0 && bzone)
		ret = dmz_invalidate_blocks(zmd, bzone, chunk_block, nr_blocks);
	if (!ret && dmz_is_seq(zone))
		atomic64_add(dmz_blk2sect(nr_blocks), &dmz->direct_sectors);

	return ret;""")
    source = replace(source, """		break;
	case STATUSTYPE_TABLE:""", """		DMEMIT(" direct_sectors=%lld", atomic64_read(&dmz->direct_sectors));
		break;
	case STATUSTYPE_TABLE:""")
    source = replace(source, '.name\t\t = "zoned",', '.name\t\t = "hc620-zoned",')
    (output / "dm-zoned-target.c").write_text(source)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    args.output.mkdir()
    stage_sd(args.source, args.output, Path(__file__).resolve().parent)
    stage_dm(args.source, args.output)
    (args.output / "Makefile").write_text(
        "obj-m := hc620-sd.o dm-hc620-zoned.o\n"
        "hc620-sd-y := hc620-sd-main.o sd_dif.o\n"
        "dm-hc620-zoned-y := dm-zoned-target.o dm-zoned-metadata.o dm-zoned-reclaim.o\n"
        "ccflags-y += -I$(srctree)/drivers/md -I$(srctree)/drivers/scsi\n"
    )


if __name__ == "__main__":
    main()
