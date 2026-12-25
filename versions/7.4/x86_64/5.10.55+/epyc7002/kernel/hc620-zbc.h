/* SPDX-License-Identifier: GPL-2.0 */
#ifndef HC620_ZBC_H
#define HC620_ZBC_H

#include <linux/blkdev.h>

bool hc620_is_raw_disk(struct block_device *bdev);
int hc620_report_zones(struct block_device *bdev, sector_t sector,
                       unsigned int max_zones, report_zones_cb report, void *data);
int hc620_zone_geometry(struct block_device *bdev, sector_t *zone_sectors,
                        unsigned int *nr_zones);
int hc620_reset_zone(struct block_device *bdev, sector_t start, sector_t length);

#endif
