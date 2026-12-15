// Package importer parses the Sigao Bible spreadsheet/CSV and imports it into SQLite.
package importer

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

const (
	translationCode = "sigao_cn"
	translationName = "思高(简体)"
	translationLang = "zh"

	maxValidationErrors = 200
	verseBatchSize      = 100
)

// Report summarizes one import run.
type Report struct {
	Rows     int      `json:"rows"`
	Books    int      `json:"books"`
	Chapters int      `json:"chapters"`
	Verses   int      `json:"verses"`
	Notes    int      `json:"notes"`
	Errors   []string `json:"errors,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

// Row is one raw data row parsed from the source file.
type Row struct {
	RowNumber  int
	Testament  string
	Category   string
	BookName   string
	ChapterRaw string
	VerseRef   string
	Text       string
}

// ValidRow is a validated row ready for insertion.
type ValidRow struct {
	RowNumber int
	Testament string
	Category  string
	BookName  string
	Chapter   int
	VerseRef  string
	Text      string
}

// bookSlugs maps the 73 Chinese Catholic (Sigao) book names to stable URL slugs.
var bookSlugs = map[string]string{
	// 旧约 (46)
	"创世纪":   "genesis",
	"出谷纪":   "exodus",
	"肋未纪":   "leviticus",
	"户籍纪":   "numbers",
	"申命纪":   "deuteronomy",
	"若苏厄书":  "joshua",
	"民长纪":   "judges",
	"卢德传":   "ruth",
	"撒慕尔纪上": "1-samuel",
	"撒慕尔纪下": "2-samuel",
	"列王纪上":  "1-kings",
	"列王纪下":  "2-kings",
	"编年纪上":  "1-chronicles",
	"编年纪下":  "2-chronicles",
	"厄斯德拉上": "ezra",
	"厄斯德拉下": "nehemiah",
	"多俾亚传":  "tobit",
	"友弟德传":  "judith",
	"艾斯德尔传": "esther",
	"玛加伯上":  "1-maccabees",
	"玛加伯下":  "2-maccabees",
	"约伯传":   "job",
	"圣咏集":   "psalms",
	"箴言":    "proverbs",
	"训道篇":   "ecclesiastes",
	"雅歌":    "song-of-songs",
	"智慧篇":   "wisdom",
	"德训篇":   "sirach",
	"依撒意亚":  "isaiah",
	"耶肋米亚":  "jeremiah",
	"哀歌":    "lamentations",
	"巴路克":   "baruch",
	"厄则克耳":  "ezekiel",
	"达尼尔":   "daniel",
	"欧瑟亚":   "hosea",
	"岳厄尔":   "joel",
	"亚毛斯":   "amos",
	"亚北底亚":  "obadiah",
	"约纳":    "jonah",
	"米该亚":   "micah",
	"纳鸿":    "nahum",
	"哈巴谷":   "habakkuk",
	"索福尼亚":  "zephaniah",
	"哈盖":    "haggai",
	"匝加利亚":  "zechariah",
	"马拉基亚":  "malachi",
	// 新约 (27)
	"玛窦福音":   "matthew",
	"马尔谷福音":  "mark",
	"路加福音":   "luke",
	"若望福音":   "john",
	"宗徒大事录":  "acts",
	"罗马书":    "romans",
	"格林多前书":  "1-corinthians",
	"格林多后书":  "2-corinthians",
	"迦拉达书":   "galatians",
	"厄弗所书":   "ephesians",
	"斐理伯书":   "philippians",
	"哥罗森书":   "colossians",
	"得撒洛尼前书": "1-thessalonians",
	"得撒洛尼后书": "2-thessalonians",
	"弟茂德前书":  "1-timothy",
	"弟茂德后书":  "2-timothy",
	"弟铎书":    "titus",
	"费肋孟书":   "philemon",
	"希伯来书":   "hebrews",
	"雅各伯书":   "james",
	"伯多禄前书":  "1-peter",
	"伯多禄后书":  "2-peter",
	"若望一书":   "1-john",
	"若望二书":   "2-john",
	"若望三书":   "3-john",
	"犹达书":    "jude",
	"默示录":    "revelation",
}

type columnIndex struct {
	testament int
	category  int
	book      int
	chapter   int
	verse     int
	text      int
}

// ParseFile reads all non-empty data rows from an .xlsx (first sheet) or .csv file.
// The first non-empty row is treated as the header. Structural/file errors are returned
// as error; per-cell validation is handled by Validate.
func ParseFile(path string) ([]Row, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".xlsx":
		return parseXLSX(path)
	case ".csv":
		return parseCSV(path)
	default:
		return nil, fmt.Errorf("不支持的文件类型 %q：仅支持 .xlsx 和 .csv", filepath.Ext(path))
	}
}

func parseXLSX(path string) ([]Row, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("打开 xlsx 文件失败：%w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("xlsx 文件没有工作表")
	}
	rowIter, err := f.Rows(sheets[0])
	if err != nil {
		return nil, fmt.Errorf("读取工作表失败：%w", err)
	}
	defer rowIter.Close()

	var idx columnIndex
	haveHeader := false
	out := make([]Row, 0, 1024)
	rowNum := 0
	for rowIter.Next() {
		rowNum++
		cells, err := rowIter.Columns()
		if err != nil {
			return nil, fmt.Errorf("读取第 %d 行失败：%w", rowNum, err)
		}
		if isRowEmpty(cells) {
			continue
		}
		if !haveHeader {
			hdr, err := parseHeader(cells)
			if err != nil {
				return nil, err
			}
			idx = hdr
			haveHeader = true
			continue
		}
		out = append(out, buildRow(rowNum, cells, idx))
	}
	if err := rowIter.Error(); err != nil {
		return nil, fmt.Errorf("读取 xlsx 失败：%w", err)
	}
	if !haveHeader {
		return nil, fmt.Errorf("文件为空，找不到表头行")
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("文件没有数据行")
	}
	return out, nil
}

func parseCSV(path string) ([]Row, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开 csv 文件失败：%w", err)
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	var idx columnIndex
	haveHeader := false
	out := make([]Row, 0, 1024)
	recordNum := 0
	for {
		rec, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("读取 csv 第 %d 条记录失败：%w", recordNum+1, err)
		}
		recordNum++
		if isRowEmpty(rec) {
			continue
		}
		if !haveHeader {
			hdr, err := parseHeader(rec)
			if err != nil {
				return nil, err
			}
			idx = hdr
			haveHeader = true
			continue
		}
		out = append(out, buildRow(recordNum, rec, idx))
	}
	if !haveHeader {
		return nil, fmt.Errorf("文件为空，找不到表头行")
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("文件没有数据行")
	}
	return out, nil
}

func parseHeader(cells []string) (columnIndex, error) {
	idx := columnIndex{testament: -1, category: -1, book: -1, chapter: -1, verse: -1, text: -1}
	positions := make(map[string]int, len(cells))
	for i, cell := range cells {
		name := cleanHeaderCell(cell)
		if name == "" {
			continue
		}
		if _, exists := positions[name]; !exists {
			positions[name] = i
		}
	}
	lookup := func(names ...string) int {
		for _, name := range names {
			if pos, ok := positions[name]; ok {
				return pos
			}
		}
		return -1
	}

	idx.testament = lookup("约别")
	idx.category = lookup("经卷类别")
	idx.book = lookup("卷名", "书卷")
	idx.chapter = lookup("章")
	idx.verse = lookup("节")
	idx.text = lookup("经文内容")

	var missing []string
	if idx.testament < 0 {
		missing = append(missing, "约别")
	}
	if idx.category < 0 {
		missing = append(missing, "经卷类别")
	}
	if idx.book < 0 {
		missing = append(missing, "卷名")
	}
	if idx.chapter < 0 {
		missing = append(missing, "章")
	}
	if idx.verse < 0 {
		missing = append(missing, "节")
	}
	if idx.text < 0 {
		missing = append(missing, "经文内容")
	}
	if len(missing) > 0 {
		return columnIndex{}, fmt.Errorf("缺少必需列：%s", strings.Join(missing, "、"))
	}
	return idx, nil
}

func cleanHeaderCell(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "\ufeff")
	return strings.TrimSpace(s)
}

func isRowEmpty(cells []string) bool {
	for _, cell := range cells {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func buildRow(rowNumber int, cells []string, idx columnIndex) Row {
	cell := func(col int) string {
		if col < 0 || col >= len(cells) {
			return ""
		}
		return strings.TrimSpace(cells[col])
	}
	return Row{
		RowNumber:  rowNumber,
		Testament:  cell(idx.testament),
		Category:   cell(idx.category),
		BookName:   cell(idx.book),
		ChapterRaw: normalizeChapterRaw(cell(idx.chapter)),
		VerseRef:   cell(idx.verse),
		Text:       cell(idx.text),
	}
}

// normalizeChapterRaw turns integer-like numeric cells (e.g. "1.0") into "1".
func normalizeChapterRaw(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if n, ok := parseChapterInt(s); ok {
		return strconv.Itoa(n)
	}
	return s
}

func parseChapterInt(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(s); err == nil {
		if n >= 1 {
			return n, true
		}
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	if f < 1 || f > 1e9 || f != math.Trunc(f) {
		return 0, false
	}
	return int(f), true
}

func isTestament(s string) bool {
	return s == "旧约" || s == "新约"
}

// Validate checks parsed rows. Rows with errors are omitted from valid; all errors are
// capped at 200 entries followed by a summary line.
func Validate(rows []Row) (valid []ValidRow, warnings, errs []string) {
	type bookMeta struct {
		testament string
		category  string
	}
	seenBooks := make(map[string]bookMeta)
	warnedUnknown := make(map[string]bool)
	suppressed := 0
	addErr := func(rowNumber int, msg string) {
		if len(errs) < maxValidationErrors {
			errs = append(errs, fmt.Sprintf("第 %d 行：%s", rowNumber, msg))
		} else {
			suppressed++
		}
	}

	for _, row := range rows {
		testament := strings.TrimSpace(row.Testament)
		category := strings.TrimSpace(row.Category)
		if category == "" {
			category = "其他"
		}
		bookName := strings.TrimSpace(row.BookName)
		chapterRaw := strings.TrimSpace(row.ChapterRaw)
		chapter, chapterOK := parseChapterInt(chapterRaw)
		verseRef := strings.TrimSpace(row.VerseRef)
		text := strings.TrimSpace(row.Text)

		rowErrCount := 0
		reportErr := func(msg string) {
			addErr(row.RowNumber, msg)
			rowErrCount++
		}

		if bookName == "" {
			reportErr("卷名为空")
		}
		testamentOK := isTestament(testament)
		if !testamentOK {
			reportErr(fmt.Sprintf("约别「%s」无效，必须为「旧约」或「新约」", testament))
		}
		if !chapterOK {
			if chapterRaw == "" {
				reportErr("章为空")
			} else {
				reportErr(fmt.Sprintf("章「%s」无效，必须为正整数", chapterRaw))
			}
		}
		if text == "" {
			reportErr("经文内容为空")
		}

		if bookName != "" {
			if _, known := bookSlugs[bookName]; !known && !warnedUnknown[bookName] {
				warnings = append(warnings, fmt.Sprintf("第 %d 行：未知卷名「%s」，将使用自动生成的 slug", row.RowNumber, bookName))
				warnedUnknown[bookName] = true
			}
			if meta, seen := seenBooks[bookName]; seen {
				if testamentOK && testament != meta.testament {
					reportErr(fmt.Sprintf("卷「%s」的约别「%s」与前文「%s」不一致", bookName, testament, meta.testament))
				}
				if category != meta.category {
					reportErr(fmt.Sprintf("卷「%s」的经卷类别「%s」与前文「%s」不一致", bookName, category, meta.category))
				}
			} else if testamentOK {
				seenBooks[bookName] = bookMeta{testament: testament, category: category}
			}
		}

		if rowErrCount == 0 {
			valid = append(valid, ValidRow{
				RowNumber: row.RowNumber,
				Testament: testament,
				Category:  category,
				BookName:  bookName,
				Chapter:   chapter,
				VerseRef:  verseRef,
				Text:      text,
			})
		}
	}
	if suppressed > 0 {
		errs = append(errs, fmt.Sprintf("……另有 %d 个错误未显示", suppressed))
	}
	return valid, warnings, errs
}

// ImportFile parses, validates and (if valid) atomically replaces the Bible content in
// SQLite. Validation failures return a Report with Errors and a nil error without touching
// the database. File and database errors return a non-nil error.
func ImportFile(ctx context.Context, sqlDB *sql.DB, path string) (Report, error) {
	rows, err := ParseFile(path)
	if err != nil {
		return Report{}, err
	}
	valid, warnings, errs := Validate(rows)
	if len(errs) > 0 {
		return Report{Rows: len(rows), Errors: errs, Warnings: warnings}, nil
	}
	if sqlDB == nil {
		return Report{}, fmt.Errorf("数据库连接为空")
	}
	report, err := importValid(ctx, sqlDB, valid)
	if err != nil {
		return Report{}, err
	}
	report.Warnings = warnings
	return report, nil
}

// CanonFullBooks is the number of books in the Catholic canon used by this site.
const CanonFullBooks = 73

// CanonMinRows guards against importing a truncated or partial Bible export.
// The canonical dataset has 35,761 rows (35,740 numbered verses + 21 notes).
const CanonMinRows = 35000

// CanonChapters is the number of chapters in the 73-book Catholic canon.
const CanonChapters = 1328

// ValidateCanon enforces a full 73-book, sufficiently complete Bible import.
// It is used by the admin upload and CLI import paths; the lower-level
// ImportFile remains available for focused unit tests and tooling.
func ValidateCanon(valid []ValidRow) []string {
	seen := make(map[string]bool, len(bookSlugs))
	chapters := make(map[string]bool, CanonChapters)
	for _, r := range valid {
		seen[r.BookName] = true
		chapters[r.BookName+"\x00"+fmt.Sprint(r.Chapter)] = true
	}
	var errs []string
	if len(seen) != CanonFullBooks {
		errs = append(errs, fmt.Sprintf("书卷数量为 %d，必须为完整的 %d 卷", len(seen), CanonFullBooks))
	}
	var missing []string
	for name := range bookSlugs {
		if !seen[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		errs = append(errs, "缺少书卷："+strings.Join(missing, "、"))
	}
	if len(chapters) != CanonChapters {
		errs = append(errs, fmt.Sprintf("章节数量为 %d，必须为完整的 %d 章", len(chapters), CanonChapters))
	}
	if len(valid) < CanonMinRows {
		errs = append(errs, fmt.Sprintf("经文行数仅 %d，低于完整圣经下限 %d，已拒绝导入以免覆盖现有数据", len(valid), CanonMinRows))
	}
	return errs
}

// ImportFileCanon validates a Bible file including the full-canon guard before
// atomically replacing the database content.
func ImportFileCanon(ctx context.Context, sqlDB *sql.DB, path string) (Report, error) {
	rows, err := ParseFile(path)
	if err != nil {
		return Report{}, err
	}
	valid, warnings, errs := Validate(rows)
	if len(errs) == 0 {
		errs = append(errs, ValidateCanon(valid)...)
	}
	if len(errs) > 0 {
		return Report{Rows: len(rows), Errors: errs, Warnings: warnings}, nil
	}
	if sqlDB == nil {
		return Report{}, fmt.Errorf("数据库连接为空")
	}
	report, err := importValid(ctx, sqlDB, valid)
	if err != nil {
		return Report{}, err
	}
	report.Warnings = warnings
	return report, nil
}

type bookPlan struct {
	name         string
	testament    string
	category     string
	slug         string
	chapters     map[int]struct{}
	chapterCount int
}

type versePlan struct {
	bookName  string
	chapter   int
	verseRef  string
	lineIndex int
	kind      string
	text      string
	hash      string
}

func prepareImport(valid []ValidRow) (books []*bookPlan, verses []versePlan) {
	byName := make(map[string]*bookPlan, 16)
	firstSeen := make([]*bookPlan, 0, 16)
	for _, row := range valid {
		bp, ok := byName[row.BookName]
		if !ok {
			bp = &bookPlan{
				name:      row.BookName,
				testament: row.Testament,
				category:  row.Category,
				chapters:  make(map[int]struct{}),
			}
			byName[row.BookName] = bp
			firstSeen = append(firstSeen, bp)
		}
		bp.chapters[row.Chapter] = struct{}{}
	}

	// Canonical order: all Old Testament books first, then New Testament books,
	// preserving first-seen order within each testament.
	books = make([]*bookPlan, 0, len(firstSeen))
	for _, bp := range firstSeen {
		if bp.testament == "旧约" {
			books = append(books, bp)
		}
	}
	for _, bp := range firstSeen {
		if bp.testament == "新约" {
			books = append(books, bp)
		}
	}
	for _, bp := range books {
		bp.chapterCount = len(bp.chapters)
	}

	usedSlugs := make(map[string]bool, len(books))
	unknownSeq := 0
	for _, bp := range books {
		if slug, ok := bookSlugs[bp.name]; ok && !usedSlugs[slug] {
			bp.slug = slug
			usedSlugs[slug] = true
			continue
		}
		for {
			unknownSeq++
			candidate := fmt.Sprintf("book-%d", unknownSeq)
			if !usedSlugs[candidate] {
				bp.slug = candidate
				usedSlugs[candidate] = true
				break
			}
		}
	}

	verses = make([]versePlan, 0, len(valid))
	lineCounters := make(map[string]int, len(books)*4)
	for _, row := range valid {
		key := row.BookName + "\x00" + strconv.Itoa(row.Chapter)
		lineCounters[key]++
		kind := "note"
		if row.VerseRef != "" {
			kind = "verse"
		}
		sum := sha256.Sum256([]byte(row.Text))
		verses = append(verses, versePlan{
			bookName:  row.BookName,
			chapter:   row.Chapter,
			verseRef:  row.VerseRef,
			lineIndex: lineCounters[key],
			kind:      kind,
			text:      row.Text,
			hash:      hex.EncodeToString(sum[:]),
		})
	}
	return books, verses
}

func importValid(ctx context.Context, sqlDB *sql.DB, valid []ValidRow) (Report, error) {
	books, verses := prepareImport(valid)

	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return Report{}, fmt.Errorf("开始事务失败：%w", err)
	}
	defer tx.Rollback()

	// Replace Bible content atomically. ai_prompts and ai_usage are intentionally kept.
	clearStmts := []string{
		`DELETE FROM ai_responses`,
		`DELETE FROM verses`,
		`DELETE FROM books`,
		`DELETE FROM translations`,
		`DELETE FROM sqlite_sequence WHERE name IN ('verses','books','translations')`,
	}
	for _, stmt := range clearStmts {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return Report{}, fmt.Errorf("清空数据失败（%s）：%w", stmt, err)
		}
	}

	res, err := tx.ExecContext(ctx,
		`INSERT INTO translations (code, name, lang) VALUES (?, ?, ?)`,
		translationCode, translationName, translationLang)
	if err != nil {
		return Report{}, fmt.Errorf("写入译本失败：%w", err)
	}
	translationID, err := res.LastInsertId()
	if err != nil {
		return Report{}, fmt.Errorf("获取译本 ID 失败：%w", err)
	}

	bookIDs := make(map[string]int64, len(books))
	bookStmt, err := tx.PrepareContext(ctx,
		`INSERT INTO books (slug, code, name, testament, category, order_index, chapter_count) VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return Report{}, fmt.Errorf("准备经卷写入语句失败：%w", err)
	}
	defer bookStmt.Close()

	chapters := 0
	for i, bp := range books {
		res, err := bookStmt.ExecContext(ctx,
			bp.slug, bp.slug, bp.name, bp.testament, bp.category, i+1, bp.chapterCount)
		if err != nil {
			return Report{}, fmt.Errorf("写入经卷「%s」失败：%w", bp.name, err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return Report{}, fmt.Errorf("获取经卷「%s」ID 失败：%w", bp.name, err)
		}
		bookIDs[bp.name] = id
		chapters += bp.chapterCount
	}

	if err := insertVerses(ctx, tx, translationID, bookIDs, verses); err != nil {
		return Report{}, err
	}

	if err := tx.Commit(); err != nil {
		return Report{}, fmt.Errorf("提交事务失败：%w", err)
	}

	var verseCount, noteCount int
	for _, v := range verses {
		if v.kind == "verse" {
			verseCount++
		} else {
			noteCount++
		}
	}
	return Report{
		Rows:     len(valid),
		Books:    len(books),
		Chapters: chapters,
		Verses:   verseCount,
		Notes:    noteCount,
	}, nil
}

func insertVerses(ctx context.Context, tx *sql.Tx, translationID int64, bookIDs map[string]int64, verses []versePlan) error {
	if len(verses) == 0 {
		return nil
	}
	var fullStmt *sql.Stmt
	defer func() {
		if fullStmt != nil {
			fullStmt.Close()
		}
	}()

	for start := 0; start < len(verses); start += verseBatchSize {
		end := start + verseBatchSize
		if end > len(verses) {
			end = len(verses)
		}
		batch := verses[start:end]
		sqlText := buildVerseInsertSQL(len(batch))

		var stmt *sql.Stmt
		var tempStmt *sql.Stmt
		if len(batch) == verseBatchSize {
			if fullStmt == nil {
				s, err := tx.PrepareContext(ctx, sqlText)
				if err != nil {
					return fmt.Errorf("准备经文写入语句失败：%w", err)
				}
				fullStmt = s
			}
			stmt = fullStmt
		} else {
			s, err := tx.PrepareContext(ctx, sqlText)
			if err != nil {
				return fmt.Errorf("准备经文写入语句失败：%w", err)
			}
			tempStmt = s
			stmt = s
		}

		args := make([]any, 0, len(batch)*8)
		missingBook := ""
		for _, v := range batch {
			bookID, ok := bookIDs[v.bookName]
			if !ok {
				missingBook = v.bookName
				break
			}
			args = append(args, translationID, bookID, v.chapter, v.verseRef, v.lineIndex, v.kind, v.text, v.hash)
		}
		if missingBook != "" {
			if tempStmt != nil {
				tempStmt.Close()
			}
			return fmt.Errorf("内部错误：经卷「%s」缺少 ID", missingBook)
		}

		_, execErr := stmt.ExecContext(ctx, args...)
		if tempStmt != nil {
			tempStmt.Close()
		}
		if execErr != nil {
			return fmt.Errorf("写入经文失败：%w", execErr)
		}
	}
	return nil
}

func buildVerseInsertSQL(rows int) string {
	var b strings.Builder
	b.WriteString("INSERT INTO verses (translation_id, book_id, chapter, verse_ref, line_index, type, text, content_hash) VALUES ")
	for i := 0; i < rows; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString("(?,?,?,?,?,?,?,?)")
	}
	return b.String()
}
