package files

import (
	"bufio"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"sort"
)

const (
	dbMagic     = "FSLFDB01"
	dbVersion   = 7
	dbHeadBytes = len(dbMagic) + 4
)

var (
	errCorruptDatabase = errors.New("files: corrupt database")
	// errFilterMismatch 表示数据库是用另一套排除规则建立的，需要重新扫描。
	errFilterMismatch = errors.New("files: filter options mismatch")
)

// defaultDatabasePath 返回文件索引数据库的默认路径。索引是缓存，放在
// 用户缓存目录，避免随 Roaming 配置同步。
func defaultDatabasePath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "Koi", "files.db")
}

// volumeSnapshot 是保存数据库时对卷状态的只读快照。
type volumeSnapshot struct {
	id            string
	root          string
	journalActive bool
	journalID     int64
	checkpoint    int64
	base          *Index
	deleted       []Ref
	delta         []RawEntry
	excluded      int
}

// snapshotVolumes 在持有 catalog 锁时复制可变部分；base 是不可变索引，
// 可以直接共享指针，写盘时不阻塞 USN 更新。
func snapshotVolumes(volumes []*volumeState) []volumeSnapshot {
	snapshots := make([]volumeSnapshot, 0, len(volumes))
	for _, volume := range volumes {
		snapshot := volumeSnapshot{
			id:            volume.id,
			root:          volume.root,
			journalActive: volume.journalActive,
			journalID:     volume.journalID,
			checkpoint:    volume.checkpoint,
			base:          volume.base,
			excluded:      volume.excluded,
		}
		if len(volume.deleted) > 0 {
			snapshot.deleted = make([]Ref, 0, len(volume.deleted))
			for ref := range volume.deleted {
				snapshot.deleted = append(snapshot.deleted, ref)
			}
		}
		if len(volume.delta) > 0 {
			count := 0
			for _, entries := range volume.delta {
				count += len(entries)
			}
			snapshot.delta = make([]RawEntry, 0, count)
			for _, entries := range volume.delta {
				snapshot.delta = append(snapshot.delta, entries...)
			}
			sort.Slice(snapshot.delta, func(i, j int) bool {
				a, b := snapshot.delta[i], snapshot.delta[j]
				if a.Record != b.Record {
					return a.Record < b.Record
				}
				if a.Parent != b.Parent {
					return a.Parent < b.Parent
				}
				return a.Name < b.Name
			})
		}
		snapshots = append(snapshots, snapshot)
	}
	return snapshots
}

// writeDatabase 原子写入数据库：先写临时文件，校验后重命名覆盖。
func writeDatabase(path string, filter FilterOptions, volumes []volumeSnapshot) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".files-*.db")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	success := false
	defer func() {
		if !success {
			temp.Close()
			os.Remove(tempPath)
		}
	}()

	checksum := crc32.NewIEEE()
	writer := bufio.NewWriterSize(io.MultiWriter(temp, checksum), 256*1024)
	out := dbEncoder{writer: writer}

	out.raw([]byte(dbMagic))
	out.u32(dbVersion)
	out.u64(filter.signature())
	out.u64(uint64(len(volumes)))
	for _, volume := range volumes {
		out.string(volume.id)
		out.string(volume.root)
		out.bool(volume.journalActive)
		out.i64(volume.journalID)
		out.i64(volume.checkpoint)
		out.index(volume.base)
		out.u64(uint64(len(volume.deleted)))
		for _, ref := range volume.deleted {
			out.u32(uint32(ref))
		}
		out.u64(uint64(len(volume.delta)))
		for _, entry := range volume.delta {
			out.u32(entry.Record)
			out.u32(entry.Parent)
			out.u32(entry.Size)
			out.u32(entry.MTime)
			out.u16(entry.Flags)
			out.string(entry.Name)
		}
		out.u64(uint64(volume.excluded))
	}
	if out.err != nil {
		return out.err
	}
	if err := writer.Flush(); err != nil {
		return err
	}
	var trailer [4]byte
	binary.LittleEndian.PutUint32(trailer[:], checksum.Sum32())
	if _, err := temp.Write(trailer[:]); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}
	success = true
	return nil
}

// readDatabase 读取数据库并重建各卷状态。格式、排除规则或校验失败都
// 返回错误，调用方应回退到全量扫描。
func readDatabase(path string, filter FilterOptions) ([]*volumeState, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() < int64(dbHeadBytes+4) {
		return nil, errCorruptDatabase
	}
	payloadSize := info.Size() - 4
	checksum := crc32.NewIEEE()
	limited := &io.LimitedReader{R: file, N: payloadSize}
	reader := bufio.NewReaderSize(io.TeeReader(limited, checksum), 128*1024)
	in := dbDecoder{reader: reader, remaining: payloadSize}

	magic := make([]byte, len(dbMagic))
	if err := in.full(magic); err != nil {
		return nil, err
	}
	if string(magic) != dbMagic {
		return nil, errCorruptDatabase
	}
	version, err := in.u32()
	if err != nil {
		return nil, err
	}
	if version != dbVersion {
		return nil, errCorruptDatabase
	}
	storedFilter, err := in.u64()
	if err != nil {
		return nil, err
	}
	if storedFilter != filter.signature() {
		return nil, errFilterMismatch
	}
	count, err := in.u64()
	if err != nil {
		return nil, err
	}
	if count > uint64(in.remaining/8) {
		return nil, errCorruptDatabase
	}
	volumes := make([]*volumeState, 0, int(count))
	for range count {
		id, err := in.string()
		if err != nil {
			return nil, err
		}
		root, err := in.string()
		if err != nil {
			return nil, err
		}
		active, err := in.bool()
		if err != nil {
			return nil, err
		}
		journalID, err := in.i64()
		if err != nil {
			return nil, err
		}
		checkpoint, err := in.i64()
		if err != nil {
			return nil, err
		}
		base, err := in.index()
		if err != nil {
			return nil, err
		}
		deletedCount, err := in.u64()
		if err != nil {
			return nil, err
		}
		if deletedCount > uint64(in.remaining/4) {
			return nil, errCorruptDatabase
		}
		var deleted map[Ref]struct{}
		if deletedCount > 0 {
			deleted = make(map[Ref]struct{}, int(deletedCount))
			for range deletedCount {
				value, err := in.u32()
				if err != nil {
					return nil, err
				}
				deleted[Ref(value)] = struct{}{}
			}
		}
		deltaCount, err := in.u64()
		if err != nil {
			return nil, err
		}
		if deltaCount > uint64(in.remaining/18) {
			return nil, errCorruptDatabase
		}
		var delta map[uint32][]RawEntry
		if deltaCount > 0 {
			delta = make(map[uint32][]RawEntry, int(deltaCount))
			for range deltaCount {
				record, err := in.u32()
				if err != nil {
					return nil, err
				}
				parent, err := in.u32()
				if err != nil {
					return nil, err
				}
				size, err := in.u32()
				if err != nil {
					return nil, err
				}
				mtime, err := in.u32()
				if err != nil {
					return nil, err
				}
				flags, err := in.u16()
				if err != nil {
					return nil, err
				}
				name, err := in.string()
				if err != nil {
					return nil, err
				}
				delta[record] = append(delta[record], RawEntry{
					Name:   name,
					Parent: parent,
					Record: record,
					Size:   size,
					MTime:  mtime,
					Flags:  flags,
				})
			}
		}
		excluded, err := in.u64()
		if err != nil {
			return nil, err
		}
		state := &volumeState{
			id:            id,
			root:          root,
			base:          base,
			delta:         delta,
			deleted:       deleted,
			journalID:     journalID,
			checkpoint:    checkpoint,
			journalActive: active,
			excluded:      int(excluded),
			filter:        filter,
		}
		state.rebuildDelta()
		volumes = append(volumes, state)
	}
	if in.remaining != 0 {
		return nil, errCorruptDatabase
	}
	var trailer [4]byte
	if _, err := io.ReadFull(file, trailer[:]); err != nil {
		return nil, err
	}
	if binary.LittleEndian.Uint32(trailer[:]) != checksum.Sum32() {
		return nil, errCorruptDatabase
	}
	return volumes, nil
}

// dbEncoder 把字段顺序写入缓冲和 CRC。
type dbEncoder struct {
	writer *bufio.Writer
	err    error
}

func (out *dbEncoder) raw(value []byte) {
	if out.err != nil {
		return
	}
	_, out.err = out.writer.Write(value)
}

func (out *dbEncoder) u16(value uint16) {
	var buf [2]byte
	binary.LittleEndian.PutUint16(buf[:], value)
	out.raw(buf[:])
}

func (out *dbEncoder) u32(value uint32) {
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], value)
	out.raw(buf[:])
}

func (out *dbEncoder) u64(value uint64) {
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], value)
	out.raw(buf[:])
}

func (out *dbEncoder) i64(value int64) {
	out.u64(uint64(value))
}

func (out *dbEncoder) bool(value bool) {
	if value {
		out.u32(1)
	} else {
		out.u32(0)
	}
}

func (out *dbEncoder) string(value string) {
	out.u64(uint64(len(value)))
	out.raw([]byte(value))
}

func (out *dbEncoder) index(index *Index) {
	if index == nil {
		index = &Index{}
	}
	out.u64(uint64(len(index.arena)))
	out.raw(index.arena)
	out.u64(uint64(len(index.names)))
	for _, name := range index.names {
		out.u32(name.Off)
		out.u32(name.Start)
	}
	out.u64(uint64(len(index.entries)))
	for _, entry := range index.entries {
		out.u32(entry.NameID)
		out.u32(entry.Parent)
	}
	out.u64(uint64(len(index.bases)))
	for _, base := range index.bases {
		out.u32(base.Size)
		out.u32(base.MTime)
	}
	out.u64(uint64(len(index.records)))
	out.raw(index.records)
	out.u64(uint64(len(index.recordBlocks)))
	for _, block := range index.recordBlocks {
		out.u32(block.first)
		out.u32(block.off)
	}
}

// dbDecoder 顺序读取并校验长度，避免损坏文件导致过大的分配。
type dbDecoder struct {
	reader    *bufio.Reader
	remaining int64
}

func (in *dbDecoder) full(buf []byte) error {
	if int64(len(buf)) > in.remaining {
		return errCorruptDatabase
	}
	if _, err := io.ReadFull(in.reader, buf); err != nil {
		return err
	}
	in.remaining -= int64(len(buf))
	return nil
}

func (in *dbDecoder) u16() (uint16, error) {
	var buf [2]byte
	if err := in.full(buf[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(buf[:]), nil
}

func (in *dbDecoder) u32() (uint32, error) {
	var buf [4]byte
	if err := in.full(buf[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(buf[:]), nil
}

func (in *dbDecoder) u64() (uint64, error) {
	var buf [8]byte
	if err := in.full(buf[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(buf[:]), nil
}

func (in *dbDecoder) i64() (int64, error) {
	value, err := in.u64()
	return int64(value), err
}

func (in *dbDecoder) bool() (bool, error) {
	value, err := in.u32()
	if err != nil {
		return false, err
	}
	switch value {
	case 0:
		return false, nil
	case 1:
		return true, nil
	default:
		return false, errCorruptDatabase
	}
}

func (in *dbDecoder) bytes() ([]byte, error) {
	size, err := in.u64()
	if err != nil {
		return nil, err
	}
	if size > uint64(in.remaining) {
		return nil, errCorruptDatabase
	}
	buf := make([]byte, int(size))
	if err := in.full(buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func (in *dbDecoder) string() (string, error) {
	buf, err := in.bytes()
	if err != nil {
		return "", err
	}
	return string(buf), nil
}

func (in *dbDecoder) index() (*Index, error) {
	arena, err := in.bytes()
	if err != nil {
		return nil, err
	}
	nameCount, err := in.u64()
	if err != nil {
		return nil, err
	}
	if nameCount > uint64(in.remaining/8) {
		return nil, errCorruptDatabase
	}
	names := make([]Name, int(nameCount))
	for i := range names {
		off, err := in.u32()
		if err != nil {
			return nil, err
		}
		start, err := in.u32()
		if err != nil {
			return nil, err
		}
		names[i] = Name{Off: off, Start: start}
	}
	entryCount, err := in.u64()
	if err != nil {
		return nil, err
	}
	if entryCount > uint64(in.remaining/8) {
		return nil, errCorruptDatabase
	}
	entries := make([]Entry, int(entryCount))
	for i := range entries {
		nameID, err := in.u32()
		if err != nil {
			return nil, err
		}
		parent, err := in.u32()
		if err != nil {
			return nil, err
		}
		entries[i] = Entry{NameID: nameID, Parent: parent}
	}
	baseCount, err := in.u64()
	if err != nil {
		return nil, err
	}
	if baseCount != entryCount || baseCount > uint64(in.remaining/8) {
		return nil, errCorruptDatabase
	}
	bases := make([]BaseRecord, int(baseCount))
	for i := range bases {
		size, err := in.u32()
		if err != nil {
			return nil, err
		}
		mtime, err := in.u32()
		if err != nil {
			return nil, err
		}
		bases[i] = BaseRecord{Size: size, MTime: mtime}
	}
	records, err := in.bytes()
	if err != nil {
		return nil, err
	}
	blockCount, err := in.u64()
	if err != nil {
		return nil, err
	}
	if blockCount > uint64(in.remaining/8) {
		return nil, errCorruptDatabase
	}
	blocks := make([]recordBlock, int(blockCount))
	for i := range blocks {
		first, err := in.u32()
		if err != nil {
			return nil, err
		}
		off, err := in.u32()
		if err != nil {
			return nil, err
		}
		blocks[i] = recordBlock{first: first, off: off}
	}
	index := &Index{
		arena:        arena,
		names:        names,
		entries:      entries,
		bases:        bases,
		records:      records,
		recordBlocks: blocks,
	}
	if err := validateIndex(index); err != nil {
		return nil, err
	}
	return index, nil
}

// validateIndex 检查数据库写入的数组之间的边界，防止损坏数据导致搜索越界。
func validateIndex(index *Index) error {
	if len(index.entries) != len(index.bases) {
		return errCorruptDatabase
	}
	if len(index.entries) > 0 && len(index.names) == 0 {
		return errCorruptDatabase
	}
	var prevOff uint32
	var prevStart uint32
	for i, name := range index.names {
		if name.Off < prevOff || int(name.Off) > len(index.arena) {
			return errCorruptDatabase
		}
		start := name.Start & startMask
		if start > uint32(len(index.entries)) {
			return errCorruptDatabase
		}
		if i > 0 && start < prevStart {
			return errCorruptDatabase
		}
		prevOff = name.Off
		prevStart = start
	}
	if len(index.names) > 0 && int(prevOff) > len(index.arena) {
		return errCorruptDatabase
	}
	if len(index.names) > 0 && prevStart >= uint32(len(index.entries)) {
		// 每个名称至少对应一个 Entry，最后一个名称的起始位置必须小于总数。
		return errCorruptDatabase
	}
	for _, entry := range index.entries {
		if int(entry.NameID) >= len(index.names) {
			return errCorruptDatabase
		}
	}
	var prevFirst uint32
	for i, block := range index.recordBlocks {
		// 同一记录号的多个硬链接可以跨编码块，连续块可能从相同记录号开始。
		if i > 0 && block.first < prevFirst {
			return errCorruptDatabase
		}
		if int(block.off) >= len(index.records) && len(index.records) > 0 {
			return errCorruptDatabase
		}
		prevFirst = block.first
	}
	return nil
}

func databaseExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}
