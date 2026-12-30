package reputation

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCipherAndBlindIndex(t *testing.T) {
	c, err := NewCipher("super-secret-reputation-master-key-32+")
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	score := 4.8
	orig := EntryPayload{
		Board:       "通识课",
		CourseName:  "人工智能的哲学基础与伦理",
		TeacherName: "陆万俭",
		Score:       &score,
		Reasons:     "给分很高，每节课发红包",
	}
	ct, err := c.EncryptJSON(orig)
	if err != nil {
		t.Fatalf("EncryptJSON: %v", err)
	}
	if strings.Contains(ct, "陆万俭") || strings.Contains(ct, "人工智能") || strings.Contains(ct, "红包") {
		t.Fatalf("ciphertext leaked plaintext: %s", ct)
	}
	var got EntryPayload
	if err := c.DecryptJSON(ct, &got); err != nil {
		t.Fatalf("DecryptJSON: %v", err)
	}
	if got.CourseName != orig.CourseName || got.TeacherName != orig.TeacherName || got.Score == nil || *got.Score != 4.8 {
		t.Fatalf("roundtrip mismatch: %+v", got)
	}

	b1 := c.BlindIndex("pair", "ai\x00lu")
	b2 := c.BlindIndex("pair", "ai\x00lu")
	b3 := c.BlindIndex("course", "ai\x00lu")
	if b1 != b2 {
		t.Fatalf("blind index not deterministic")
	}
	if b1 == b3 {
		t.Fatalf("blind index missing domain separation")
	}

	cOther, _ := NewCipher("another-totally-different-master-key-32+")
	if err := cOther.DecryptJSON(ct, &got); err == nil {
		t.Fatalf("expected decrypt failure with wrong key")
	}
}

func TestNormalizeAndTags(t *testing.T) {
	if got := NormalizeCourseName("微积分 Ⅱ（上）", nil); got != "微积分ii(上)" {
		t.Fatalf("NormalizeCourseName got %q", got)
	}
	ts := NormalizeTeachers("孙骜（孙老师）, 雷琼，", nil)
	if len(ts) != 2 || ts[0] != "孙骜" || ts[1] != "雷琼" {
		t.Fatalf("NormalizeTeachers got %v", ts)
	}
	cnt, low, att, exam, grade := ExtractTagsAndSample("选课通：评分5.0｜1人评课｜文字评课1条", "几乎不点名", "开卷", "90分以上")
	if cnt != 1 || !low || att != "少点名" || exam != "开卷" || grade != "给分友好" {
		t.Fatalf("unexpected tags: cnt=%d low=%v att=%s exam=%s grade=%s", cnt, low, att, exam, grade)
	}
}

func TestCMSImportDiffManualProtectionAndBackup(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore()
	c, _ := NewCipher("test-master-key-for-reputation-cms-01234")
	svc := NewService(st, c)
	actor := Actor{ID: "u1", Name: "admin"}

	s45 := 4.5
	s20 := 2.0
	res, err := svc.ImportEntriesDirect(ctx, []EntryPayload{
		{CourseName: "概率论", TeacherName: "张三", Score: &s45, Reasons: "好老师"},
		{CourseName: "高数", TeacherName: "李四", Score: &s20, Reasons: "严格"},
	}, false, actor)
	if err != nil || res.Added != 2 {
		t.Fatalf("initial import failed: %+v err=%v", res, err)
	}

	// Verify stored Mongo docs contain zero plaintext.
	rawDocs, _ := st.ListAllEncryptedEntries(ctx)
	for _, d := range rawDocs {
		b, _ := json.Marshal(d)
		s := string(b)
		for _, leak := range []string{"概率论", "张三", "好老师", "高数", "李四", "严格"} {
			if strings.Contains(s, leak) {
				t.Fatalf("encrypted doc leaked plaintext %q: %s", leak, s)
			}
		}
	}

	// Three-tier matching + black warning.
	bExact := svc.MatchCourse("概率论", "张三,")
	if bExact.MatchLevel != MatchExact || bExact.Tier != TierRed {
		t.Fatalf("expected exact red, got %+v", bExact)
	}
	bTeacher := svc.MatchCourse("未知课程", "李四")
	if bTeacher.MatchLevel != MatchTeacherOnly || !bTeacher.TeacherBlackWarning {
		t.Fatalf("expected teacher_only black warning, got %+v", bTeacher)
	}

	// Manual edit protection.
	list := svc.AdminSearch(AdminQuery{Query: "概率论"})
	if len(list.Items) != 1 {
		t.Fatalf("expected 1 search item, got %d", len(list.Items))
	}
	s50 := 5.0
	edited := list.Items[0].Payload
	edited.Score = &s50
	if _, err := svc.AdminUpdate(ctx, list.Items[0].EntryID, edited, StatusActive, actor); err != nil {
		t.Fatalf("AdminUpdate: %v", err)
	}

	s30 := 3.0
	res2, err := svc.ImportEntriesDirect(ctx, []EntryPayload{
		{CourseName: "概率论", TeacherName: "张三", Score: &s30, Reasons: "新表旧分"},
	}, false, actor)
	if err != nil || res2.Skipped != 1 || res2.Updated != 0 {
		t.Fatalf("expected manual conflict skip, got %+v err=%v", res2, err)
	}
	after, _ := svc.AdminGet(list.Items[0].EntryID)
	if after.Payload.Score == nil || *after.Payload.Score != 5.0 {
		t.Fatalf("manual edit was overwritten: %+v", after)
	}

	// Alias mapping resolves immediately.
	if err := svc.AdminUpsertAlias(ctx, AliasPayload{Kind: AliasTeacher, From: "三哥", To: "张三"}, actor); err != nil {
		t.Fatalf("AdminUpsertAlias: %v", err)
	}
	bAlias := svc.MatchCourse("概率论", "三哥")
	if bAlias.MatchLevel != MatchExact {
		t.Fatalf("expected alias match exact, got %+v", bAlias)
	}

	// Encrypted backup & restore into a fresh store.
	encBackup, err := svc.AdminExportBackup(ctx, actor)
	if err != nil {
		t.Fatalf("AdminExportBackup: %v", err)
	}
	if strings.Contains(string(encBackup), "概率论") {
		t.Fatalf("backup leaked plaintext")
	}
	svc2 := NewService(NewMemoryStore(), c)
	restored, err := svc2.AdminRestoreBackup(ctx, encBackup, actor)
	if err != nil || restored.Added != 2 {
		t.Fatalf("AdminRestoreBackup: %+v err=%v", restored, err)
	}
	if svc2.MatchCourse("概率论", "三哥").MatchLevel != MatchExact {
		t.Fatalf("restored alias/entry failed to match")
	}

	audits, err := svc.AdminListAudit(ctx, 20)
	if err != nil || len(audits) < 3 {
		t.Fatalf("expected decrypted audit logs, got %d err=%v", len(audits), err)
	}
}

func TestRealExcelAndCatalogCoverage(t *testing.T) {
	xlsxPath := filepath.Join("..", "..", "docs", "广东财经大学选课口碑合并总榜（小红书+广财选课通，1360条）.xlsx")
	raw, err := os.ReadFile(xlsxPath)
	if err != nil {
		t.Skipf("source xlsx not present (already cleaned up): %v", err)
	}
	entries, warnings, err := ParseExcelBytes(raw)
	if err != nil {
		t.Fatalf("ParseExcelBytes: %v", err)
	}
	t.Logf("parsed %d entries (%d warnings)", len(entries), len(warnings))
	if len(entries) < 1350 {
		t.Fatalf("expected ~1360 entries, got %d", len(entries))
	}

	c, _ := NewCipher("test-real-xlsx-master-key-0123456789")
	svc := NewService(NewMemoryStore(), c)
	ctx := context.Background()
	res, err := svc.ImportEntriesDirect(ctx, entries, false, Actor{ID: "cli", Name: "test"})
	if err != nil {
		t.Fatalf("ImportEntriesDirect: %v", err)
	}
	t.Logf("import result: %+v", res)

	csvPath := filepath.Join("..", "..", "recon", "courses-all.csv")
	f, err := os.Open(csvPath)
	if err != nil {
		t.Skipf("courses-all.csv not present: %v", err)
	}
	defer f.Close()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil || len(records) < 2 {
		t.Fatalf("read csv: %v", err)
	}
	cols := map[string]int{}
	for i, h := range records[0] {
		cols[strings.TrimPrefix(strings.TrimSpace(h), "\ufeff")] = i
	}
	total, exact, teacherOnly, courseOnly, none := 0, 0, 0, 0, 0
	for _, row := range records[1:] {
		total++
		b := svc.MatchCourse(row[cols["kcmc"]], row[cols["teacher"]])
		switch b.MatchLevel {
		case MatchExact:
			exact++
		case MatchTeacherOnly:
			teacherOnly++
		case MatchCourseOnly:
			courseOnly++
		default:
			none++
		}
	}
	coverage := float64(total-none) / float64(total)
	t.Logf("catalog match coverage: total=%d exact=%d teacherOnly=%d courseOnly=%d none=%d (%.1f%%)", total, exact, teacherOnly, courseOnly, none, coverage*100)
	if coverage < 0.90 {
		t.Fatalf("expected >90%% coverage, got %.1f%%", coverage*100)
	}
}
