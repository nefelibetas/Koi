package files

import (
	"testing"

	"koi/internal/modules/ntfs"
)

func rankedTestCatalog(t *testing.T) *Catalog {
	t.Helper()
	catalog := NewCatalog(nil)
	catalog.scanner = fakeScanner{
		volumes: []ntfs.Volume{{ID: "C:", MountPoint: `C:\`}},
		batches: [][]ntfs.Entry{{
			{Name: "Users", Parent: RootRecord, Record: 10, Flags: ntfs.FlagDirectory},
			{Name: "Alice", Parent: 10, Record: 20, Flags: ntfs.FlagDirectory},
			{Name: "report-1.txt", Parent: RootRecord, Record: 30, Size: 1},
			{Name: "report-2.txt", Parent: RootRecord, Record: 31, Size: 1},
			{Name: "report-3.txt", Parent: RootRecord, Record: 32, Size: 1},
			{Name: "aaa-report-cold.txt", Parent: RootRecord, Record: 33, Size: 1},
			{Name: "zzz-report-hot.txt", Parent: RootRecord, Record: 34, Size: 1},
			{Name: "Mixed-Report.PDF", Parent: 20, Record: 35, Size: 1},
			{Name: "a.pdf", Parent: RootRecord, Record: 36, Size: 1},
			{Name: "z.pdf", Parent: RootRecord, Record: 37, Size: 1},
		}},
	}
	built, err := catalog.scanAll()
	if err != nil {
		t.Fatal(err)
	}
	catalog.volumes = built
	return catalog
}

func resultNames(results []Result) []string {
	names := make([]string, len(results))
	for i := range results {
		names[i] = results[i].Name
	}
	return names
}

func TestSearchLimitRankedWithinTiers(t *testing.T) {
	catalog := rankedTestCatalog(t)

	// 同层级内热度高的在前；不跨匹配层级：前缀匹配始终排在包含匹配前。
	ranked := []RankedPath{
		{Path: `c:\zzz-report-hot.txt`, Score: 100},
		{Path: `c:\users\alice\mixed-report.pdf`, Score: 50},
		{Path: `c:\report-3.txt`, Score: 300},
	}
	results, hasMore := catalog.SearchLimitRanked("report", 10, ranked)
	names := resultNames(results)
	want := []string{
		"report-3.txt", "report-1.txt", "report-2.txt",
		"zzz-report-hot.txt", "Mixed-Report.PDF", "aaa-report-cold.txt",
	}
	if len(names) != len(want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("names = %v, want %v", names, want)
		}
	}
	if hasMore {
		t.Fatal("hasMore should be false")
	}
	// 路径反查返回索引里的规范路径，而不是热榜里的全小写路径。
	if results[4].Path != `C:\Users\Alice\Mixed-Report.PDF` {
		t.Fatalf("canonical path = %q", results[4].Path)
	}

	// 含热门项的结果即使不在原前 limit 条里也会补入，并正确报告还有更多。
	results, hasMore = catalog.SearchLimitRanked("report", 4, ranked)
	if got := resultNames(results); len(got) != 4 || got[3] != "zzz-report-hot.txt" {
		t.Fatalf("limit 4 names = %v", got)
	}
	if !hasMore {
		t.Fatal("limit 4 should have more results")
	}
	// limit 只够前缀匹配时，热门的包含匹配不会抢占前缀结果。
	results, hasMore = catalog.SearchLimitRanked("report", 3, ranked)
	if got := resultNames(results); len(got) != 3 || got[0] != "report-3.txt" || got[2] != "report-2.txt" {
		t.Fatalf("limit 3 names = %v", got)
	}
	if !hasMore {
		t.Fatal("limit 3 should have more results")
	}

	// 不存在的路径直接跳过；没有任何热项参与时保持原顺序。
	results, _ = catalog.SearchLimitRanked("report", 10, []RankedPath{{Path: `c:\ghost\report-9.txt`, Score: 500}})
	wantBaseline := []string{
		"report-1.txt", "report-2.txt", "report-3.txt",
		"aaa-report-cold.txt", "Mixed-Report.PDF", "zzz-report-hot.txt",
	}
	if got := resultNames(results); len(got) != len(wantBaseline) {
		t.Fatalf("ghost ranked results = %v", got)
	}
	for i := range wantBaseline {
		if results[i].Name != wantBaseline[i] {
			t.Fatalf("baseline order changed: %v", resultNames(results))
		}
	}
}

func TestSearchFilteredRankedEmptyQuery(t *testing.T) {
	catalog := rankedTestCatalog(t)
	filters := []Filter{mustFilter(t, "ext:pdf")}

	results, hasMore := catalog.SearchFiltered("", filters, 1)
	if got := resultNames(results); len(got) != 1 || got[0] != "a.pdf" || !hasMore {
		t.Fatalf("baseline filtered = %v hasMore=%v", got, hasMore)
	}

	// 只有过滤条件时，热门的 z.pdf 即使不在原前 1 条里也会被提到前面。
	results, hasMore = catalog.SearchFilteredRanked("", filters, 1, []RankedPath{{Path: `c:\z.pdf`, Score: 10}})
	if got := resultNames(results); len(got) != 1 || got[0] != "z.pdf" || !hasMore {
		t.Fatalf("ranked filtered = %v hasMore=%v", got, hasMore)
	}

	// 不满足过滤条件的常用文件不会被补入。
	results, _ = catalog.SearchFilteredRanked("", filters, 10, []RankedPath{{Path: `c:\zzz-report-hot.txt`, Score: 99}})
	for _, result := range results {
		if result.Name == "zzz-report-hot.txt" {
			t.Fatalf("filter mismatch injected: %v", resultNames(results))
		}
	}

	// 带关键词与过滤条件时同样生效；in: 过滤对热项路径同样检查。
	filters = append(filters, mustFilter(t, `in:C:\Users`))
	results, _ = catalog.SearchFilteredRanked("report", filters, 10, []RankedPath{
		{Path: `c:\zzz-report-hot.txt`, Score: 99},
		{Path: `c:\users\alice\mixed-report.pdf`, Score: 10},
	})
	if got := resultNames(results); len(got) != 1 || got[0] != "Mixed-Report.PDF" {
		t.Fatalf("query+filter ranked = %v", got)
	}
}

func TestSearchRankedDeltaEntry(t *testing.T) {
	catalog := rankedTestCatalog(t)
	state := catalog.volumes[0]
	state.applyChanges([]ntfs.Change{{
		USN: 1, Reason: ntfs.ReasonFileCreate, Record: 50, Parent: RootRecord,
		Name: "delta-report.txt", Size: 3, MTime: 100,
	}})
	results, _ := catalog.SearchLimitRanked("report", 10, []RankedPath{{Path: `c:\delta-report.txt`, Score: 500}})
	// delta-report.txt 是包含匹配，排在前缀匹配之后、其余包含匹配之前。
	if len(results) < 4 || results[3].Name != "delta-report.txt" {
		t.Fatalf("delta ranked = %v", resultNames(results))
	}
}
