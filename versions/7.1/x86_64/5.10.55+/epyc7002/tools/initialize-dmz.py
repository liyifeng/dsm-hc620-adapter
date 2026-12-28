#!/usr/bin/env python3
"""Initialize dm-zoned v1 metadata on a host-managed ZBC drive.

This overwrites metadata in the first conventional zones and resets any
non-empty sequential zones. It refuses incompatible device types,
geometry mismatches, and non-empty sequential zones without --reset.
"""
import argparse
import ctypes
import fcntl
import hashlib
import os
import struct
import stat
import sys

SG_IO = 0x2285
SG_DXFER_FROM_DEV = -3
SG_DXFER_NONE = -1
ZBC_IN = 0x95
ZBC_OUT = 0x94
REPORT_ZONES = 0x00
RESET_WP = 0x04
BLOCK_SIZE = 4096
ZONE_BYTES = 256 * 1024 * 1024
SECTOR_BYTES = 512  # Linux sysfs size, independent of the native LBA size
DMZ_MAP_ENTRIES = BLOCK_SIZE // 8
DMZ_MAGIC = (ord('D') << 24) | (ord('Z') << 16) | (ord('B') << 8) | ord('D')

class SgIoHdr(ctypes.Structure):
    _fields_ = [
        ('interface_id', ctypes.c_int), ('dxfer_direction', ctypes.c_int),
        ('cmd_len', ctypes.c_ubyte), ('mx_sb_len', ctypes.c_ubyte),
        ('iovec_count', ctypes.c_ushort), ('dxfer_len', ctypes.c_uint),
        ('dxferp', ctypes.c_void_p), ('cmdp', ctypes.c_void_p),
        ('sbp', ctypes.c_void_p), ('timeout', ctypes.c_uint),
        ('flags', ctypes.c_uint), ('pack_id', ctypes.c_int),
        ('usr_ptr', ctypes.c_void_p), ('status', ctypes.c_ubyte),
        ('masked_status', ctypes.c_ubyte), ('msg_status', ctypes.c_ubyte),
        ('sb_len_wr', ctypes.c_ubyte), ('host_status', ctypes.c_ushort),
        ('driver_status', ctypes.c_ushort), ('resid', ctypes.c_int),
        ('duration', ctypes.c_uint), ('info', ctypes.c_uint),
    ]

def sg_cmd(fd, cdb, direction, data=None):
    cdb_buf = ctypes.create_string_buffer(bytes(cdb), len(cdb))
    sense = ctypes.create_string_buffer(64)
    data_buf = ctypes.create_string_buffer(data) if data is not None else None
    hdr = SgIoHdr()
    hdr.interface_id = ord('S')
    hdr.dxfer_direction = direction
    hdr.cmd_len = len(cdb)
    hdr.mx_sb_len = len(sense)
    hdr.dxfer_len = len(data_buf) if data_buf is not None else 0
    hdr.dxferp = ctypes.addressof(data_buf) if data_buf is not None else None
    hdr.cmdp = ctypes.addressof(cdb_buf)
    hdr.sbp = ctypes.addressof(sense)
    hdr.timeout = 120000
    fcntl.ioctl(fd, SG_IO, hdr)
    if hdr.status or hdr.host_status or hdr.driver_status:
        raise RuntimeError('SCSI command failed: status=%d host=%d driver=%d sense=%s' %
                           (hdr.status, hdr.host_status, hdr.driver_status,
                            bytes(sense[:hdr.sb_len_wr]).hex()))
    if hdr.resid < 0 or hdr.resid > hdr.dxfer_len:
        raise RuntimeError('Invalid SCSI transfer length')
    return data_buf.raw[:hdr.dxfer_len - hdr.resid] if data_buf is not None else b''

def disk_geometry(sysfs_disk):
    # Linux size and dm tables use 512-byte units. REPORT ZONES, its write
    # pointers and RESET WRITE POINTER all use native logical block addresses.
    with open(os.path.join(sysfs_disk, 'device/type')) as f:
        if f.read().strip() != '20':
            raise SystemExit('Expected a host-managed TYPE_ZBC device')
    with open(os.path.join(sysfs_disk, 'queue/logical_block_size')) as f:
        logical = int(f.read())
    with open(os.path.join(sysfs_disk, 'size')) as f:
        size = int(f.read()) * SECTOR_BYTES
    if logical < SECTOR_BYTES or BLOCK_SIZE % logical:
        raise SystemExit('Logical block size is incompatible with 4 KiB metadata')
    if size % ZONE_BYTES or size // ZONE_BYTES <= 18:
        raise SystemExit('Unsupported zoned disk capacity')
    return size // logical, logical

def verify_capacity(fd, capacity, logical):
    cdb = bytearray(16)
    cdb[0:2] = bytes((0x9e, 0x10))  # READ CAPACITY(16)
    cdb[10:14] = struct.pack('>I', 32)
    data = sg_cmd(fd, cdb, SG_DXFER_FROM_DEV, 32)
    if len(data) != 32 or struct.unpack_from('>QI', data) != (capacity - 1, logical):
        raise SystemExit('SCSI capacity or logical block size disagrees with sysfs')

def report_zones(fd, capacity):
    zones = []
    sector = 0
    while sector < capacity:
        alloc = 128 * 1024
        cdb = bytearray(16)
        cdb[0] = ZBC_IN
        cdb[1] = REPORT_ZONES
        cdb[2:10] = struct.pack('>Q', sector)
        cdb[10:14] = struct.pack('>I', alloc)
        cdb[14] = 0x80
        raw = sg_cmd(fd, cdb, SG_DXFER_FROM_DEV, alloc)
        if len(raw) < 64:
            raise SystemExit('Truncated REPORT ZONES header')
        rep_len = struct.unpack_from('>I', raw, 0)[0]
        if rep_len % 64 or rep_len > len(raw) - 64:
            raise SystemExit('Truncated REPORT ZONES descriptors')
        count = rep_len // 64
        if not count:
            break
        for i in range(count):
            off = 64 + i * 64
            ztype = raw[off] & 0x0f
            cond = (raw[off + 1] >> 4) & 0x0f
            length, start, wp = struct.unpack_from('>QQQ', raw, off + 8)
            zones.append((start, length, wp, ztype, cond))
        next_sector = zones[-1][0] + zones[-1][1]
        if next_sector <= sector:
            raise RuntimeError('REPORT ZONES returned a non-advancing range')
        sector = next_sector
    return zones

def crc32_le(seed, data):
    crc = seed
    for byte in data:
        crc ^= byte
        for _ in range(8):
            crc = (crc >> 1) ^ (0xedb88320 if crc & 1 else 0)
    return crc & 0xffffffff

def reset_zone(fd, start):
    cdb = bytearray(16)
    cdb[0] = ZBC_OUT
    cdb[1] = RESET_WP
    cdb[2:10] = struct.pack('>Q', start)
    sg_cmd(fd, cdb, SG_DXFER_NONE)

def pwrite_all(fd, data, offset):
    view = memoryview(data)
    while view:
        written = os.pwrite(fd, view, offset)
        if written <= 0:
            raise OSError('short write at byte %d' % offset)
        offset += written
        view = view[written:]

def find_zoned_disk():
    matches = []
    for name in os.listdir('/sys/block'):
        base = os.path.join('/sys/block', name, 'device')
        try:
            device_type = open(os.path.join(base, 'type')).read().strip()
        except OSError:
            continue
        if name.startswith('hc620_') and device_type == '20':
            matches.append(name)
    if len(matches) != 1:
        raise SystemExit('Expected exactly one private zoned disk in /sys/block; found %r; pass --disk explicitly' % matches)
    return matches[0]

def resolve_sg(device_name, explicit_sg):
    if explicit_sg:
        return explicit_sg
    sg_dir = os.path.join('/sys/block', device_name, 'device', 'scsi_generic')
    try:
        names = sorted(name for name in os.listdir(sg_dir) if name.startswith('sg'))
    except OSError:
        names = []
    if len(names) != 1:
        raise SystemExit('Could not uniquely resolve SCSI generic node for %s; pass --sg explicitly (found %r)' %
                         (device_name, names))
    return os.path.join('/dev', names[0])

def native_zoned_header(block):
    # Match the manager's non-forced, single-device Btrfs Zoned check.
    if (block[64:72] != b'_BHRfS_M' or struct.unpack_from('<Q', block, 48)[0] != 65536 or
            struct.unpack_from('<Q', block, 136)[0] != 1 or
            not (struct.unpack_from('<Q', block, 188)[0] & (1 << 12)) or
            struct.unpack_from('<H', block, 196)[0] != 0):
        return False
    crc = 0xffffffff
    for byte in block[32:]:
        crc ^= byte
        for _ in range(8):
            crc = (crc >> 1) ^ (0x82f63b78 if crc & 1 else 0)
    return (crc ^ 0xffffffff) == struct.unpack_from('<I', block)[0]

def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--sg', default=None, help='SCSI generic device; auto-detected from sysfs when omitted')
    ap.add_argument('--disk', default=None, help='private zoned block device; auto-detected when omitted')
    ap.add_argument('--reset', action='store_true', help='reset non-empty sequential zones')
    ap.add_argument('--wwid', required=True, help='expected SCSI WWID of the authorized disk')
    ap.add_argument('--serial', help='physical serial number confirmed before writing')
    ap.add_argument('--fingerprint', help='SHA-256 of the disk blocks checked by Manager')
    ap.add_argument('--force-foreign', action='store_true',
                    help='confirm erasure of an existing or unrecognized filesystem')
    ap.add_argument('--write', action='store_true', help='perform initialization writes')
    args = ap.parse_args()
    if args.force_foreign and not (args.write and args.reset):
        raise SystemExit('Forced format requires --write and --reset')
    if args.write and (not args.serial or not args.fingerprint):
        raise SystemExit('A confirmed serial and layout fingerprint are required')

    disk_name = os.path.basename(os.path.normpath(args.disk)) if args.disk else find_zoned_disk()
    sysfs_disk = os.path.join('/sys/block', disk_name)
    if not disk_name.startswith('hc620_') or not disk_name[6:].isdigit():
        raise SystemExit('Expected a private zoned block device')
    capacity, logical = disk_geometry(sysfs_disk)
    with open(os.path.join(sysfs_disk, 'device/wwid')) as f:
        if f.read().strip() != args.wwid:
            raise SystemExit('Refusing to initialize a different disk')
    disk_path = os.path.join('/dev', disk_name)
    if args.disk and args.disk != disk_path:
        raise SystemExit('Use the direct /dev node for the authorized disk')
    sg_path = resolve_sg(disk_name, None)
    if args.sg and args.sg != sg_path:
        raise SystemExit('SCSI generic node does not match the authorized disk')
    holders_dir = os.path.join(sysfs_disk, 'holders')
    holders = sorted(os.listdir(holders_dir)) if os.path.isdir(holders_dir) else []
    if args.write and holders:
        raise SystemExit('Refusing metadata writes while %s has active holders: %r; remove the dm-zoned mapping first' %
                         (disk_name, holders))
    sgfd = os.open(sg_path, os.O_RDONLY if not args.reset else os.O_RDWR)
    verify_capacity(sgfd, capacity, logical)
    zones = report_zones(sgfd, capacity)
    if (not zones or zones[0][0] != 0 or
            any(a[0] + a[1] != b[0] for a, b in zip(zones, zones[1:])) or
            zones[-1][0] + zones[-1][1] != capacity):
        raise SystemExit('Zone report does not cover the disk capacity')
    zone_lbas = zones[0][1]
    if zone_lbas * logical != ZONE_BYTES or capacity % zone_lbas:
        raise SystemExit('Unexpected zone geometry')
    if any(z[1] != zone_lbas for z in zones):
        raise SystemExit('Runt or non-uniform zone found; refusing format')
    random_zones = [z for z in zones if z[3] == 1]
    if len(random_zones) < 3 or any(z[3] not in (1, 2, 3) for z in zones):
        raise SystemExit('Unsupported zone types')
    if any(z[4] in (0xd, 0xf) for z in zones):
        raise SystemExit('Read-only or offline zones found')
    if any(z[3] != 1 and z[4] != 1 and z[2] != z[0] for z in zones) and not args.reset:
        raise SystemExit('Non-empty sequential zones exist; rerun with --reset after review')
    first_run = []
    for z in zones:
        if z[3] != 1:
            break
        first_run.append(z)
    if len(first_run) != len(random_zones):
        raise SystemExit('Conventional zones are not a single prefix; unsupported layout')

    zone_blocks = zone_lbas * logical // BLOCK_SIZE
    nr_zones = len(zones)
    usable = len(zones)
    nr_reserved_seq = 16
    zone_bitmap_blocks = zone_blocks >> 15
    nr_bitmap_blocks = nr_zones * zone_bitmap_blocks
    bitmap_zones = (nr_bitmap_blocks + zone_blocks - 1) // zone_blocks
    nr_chunks_est = usable - (bitmap_zones + nr_reserved_seq)
    nr_map_blocks_est = (nr_chunks_est + DMZ_MAP_ENTRIES - 1) // DMZ_MAP_ENTRIES
    nr_meta_blocks_est = 1 + nr_map_blocks_est + nr_bitmap_blocks
    nr_meta_zones = (nr_meta_blocks_est + zone_blocks - 1) // zone_blocks
    total_meta_zones = nr_meta_zones * 2
    if total_meta_zones >= len(random_zones) or nr_zones - len(random_zones) <= nr_reserved_seq:
        raise SystemExit('Insufficient conventional or sequential zones for mapping')
    nr_chunks = usable - (total_meta_zones + nr_reserved_seq)
    nr_map_blocks = (nr_chunks + DMZ_MAP_ENTRIES - 1) // DMZ_MAP_ENTRIES
    nr_meta_blocks = 1 + nr_map_blocks + nr_bitmap_blocks
    actual_meta_zones = (nr_meta_blocks + zone_blocks - 1) // zone_blocks
    if actual_meta_zones != nr_meta_zones or nr_meta_blocks > 0xffffffff:
        raise SystemExit('Metadata geometry changed during sizing; refusing')

    print('disk=%s sg=%s logical_bytes=%d zones=%d conventional=%d sequential=%d zone_lbas=%d' %
          (disk_path, sg_path, logical, nr_zones, len(random_zones), len(zones)-len(random_zones), zone_lbas))
    print('layout: metadata_zones_per_copy=%d total_metadata_zones=%d chunks=%d maps=%d bitmap_blocks=%d' %
          (nr_meta_zones, total_meta_zones, nr_chunks, nr_map_blocks, nr_bitmap_blocks))
    print('will overwrite about %.1f MiB of metadata in the first %d conventional zones' %
          (nr_meta_blocks * 2 * BLOCK_SIZE / (1024 * 1024), total_meta_zones))
    dirty = [z for z in zones if z[3] != 1 and z[4] != 1 and z[2] != z[0]]
    if dirty:
        print('non-empty sequential zones requiring reset:', len(dirty))
    if not args.write:
        print('dry run only; pass --write to perform the metadata initialization')
        return
    if dirty and not args.reset:
        raise SystemExit('reset permission missing')

    if os.path.exists('/sys/block/' + disk_name + '/ro'):
        with open('/sys/block/' + disk_name + '/ro') as f:
            if f.read().strip() != '0':
                raise SystemExit('Disk driver is read only')
    diskfd = os.open(disk_path, os.O_RDWR | os.O_EXCL | os.O_NOFOLLOW)
    # Recheck both opened descriptors after locking, before the first reset.
    for fd, base, kind in ((diskfd, sysfs_disk, stat.S_ISBLK),
                           (sgfd, os.path.join('/sys/class/scsi_generic', os.path.basename(sg_path)), stat.S_ISCHR)):
        st = os.fstat(fd)
        dev = '%d:%d' % (os.major(st.st_rdev), os.minor(st.st_rdev))
        if not kind(st.st_mode) or open(base + '/dev').read().strip() != dev:
            raise SystemExit('Device node has changed')
        if (open(base + '/device/wwid').read().strip() != args.wwid or
                open(base + '/device/vpd_pg80', 'rb').read()[4:].strip() != args.serial.encode()):
            raise SystemExit('Disk identity has changed')
    if disk_geometry(sysfs_disk) != (capacity, logical):
        raise SystemExit('Disk geometry changed before initialization')
    verify_capacity(sgfd, capacity, logical)
    if os.listdir(holders_dir):
        raise SystemExit('Disk is in use')
    digest = hashlib.sha256()
    for block in (0, 1, 16, 16384, zone_blocks, max(2, nr_meta_zones) * zone_blocks):
        buf = os.pread(diskfd, BLOCK_SIZE, block * BLOCK_SIZE)
        if len(buf) != BLOCK_SIZE:
            raise SystemExit('Short read during final disk verification')
        if (block == 0 or block >= zone_blocks) and buf[:4] == b'DBZD':
            raise SystemExit('Existing dm-zoned metadata detected')
        if block == 0:
            first = buf
        digest.update(buf)
    if digest.hexdigest() != args.fingerprint:
        raise SystemExit('Disk contents changed since confirmation')
    blank = digest.digest() == hashlib.sha256(bytes(6 * BLOCK_SIZE)).digest()
    foreign = not blank and not native_zoned_header(first)
    if foreign != args.force_foreign:
        raise SystemExit('Disk layout does not match forced format confirmation')
    if dirty and blank:
        raise SystemExit('Blank headers but written sequential zones. Inspect disk manually.')
    if args.reset:
        for i, z in enumerate(dirty, 1):
            reset_zone(sgfd, z[0])
            if i % 128 == 0:
                print('reset %d/%d sequential zones' % (i, len(dirty)), flush=True)

    unmapped = struct.pack('<II', 0xffffffff, 0xffffffff)
    map_block = b''.join([unmapped] * DMZ_MAP_ENTRIES)
    zero_chunk = bytes(4 * 1024 * 1024)
    sb_block = zones[0][0] * logical // BLOCK_SIZE
    bitmap_start = sb_block + 1 + nr_map_blocks
    secondary_offset = nr_meta_zones * zone_blocks
    for copy_offset in (0, secondary_offset):
        pwrite_all(diskfd, map_block * nr_map_blocks,
                   (copy_offset + sb_block + 1) * BLOCK_SIZE)
        remaining = nr_bitmap_blocks * BLOCK_SIZE
        offset = (copy_offset + bitmap_start) * BLOCK_SIZE
        while remaining:
            chunk = min(remaining, len(zero_chunk))
            pwrite_all(diskfd, zero_chunk[:chunk], offset)
            offset += chunk
            remaining -= chunk
        sb = bytearray(BLOCK_SIZE)
        struct.pack_into('<IIQQIIIII', sb, 0, DMZ_MAGIC, 1, 1,
                         sb_block + copy_offset, nr_meta_blocks,
                         nr_reserved_seq, nr_chunks, nr_map_blocks,
                         nr_bitmap_blocks)
        struct.pack_into('<I', sb, 44, crc32_le(1, sb))
        pwrite_all(diskfd, sb, (sb_block + copy_offset) * BLOCK_SIZE)
        print('wrote metadata copy at block %d' % (sb_block + copy_offset), flush=True)
    os.fsync(diskfd)
    os.close(diskfd)
    os.close(sgfd)
    print('metadata format complete')

if __name__ == '__main__':
    main()
