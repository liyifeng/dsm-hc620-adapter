obj-m := hc620-sd.o dm-hc620-zoned.o
hc620-sd-y := hc620-sd-main.o sd_dif.o
dm-hc620-zoned-y := dm-zoned-target.o dm-zoned-metadata.o dm-zoned-reclaim.o
ccflags-y += -I$(srctree)/drivers/md -I$(srctree)/drivers/scsi
