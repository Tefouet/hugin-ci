package quality

import (
	"crypto/sha256"
	"encoding/hex"
	"hash/fnv"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxDupFileSize is the largest file considered for duplicate detection.
const maxDupFileSize = 1 << 20

var sourceExts = map[string]bool{
	".go": true, ".js": true, ".jsx": true, ".mjs": true, ".cjs": true, ".ts": true, ".tsx": true,
	".py": true, ".rs": true, ".java": true, ".kt": true, ".swift": true, ".c": true, ".h": true,
	".cc": true, ".cpp": true, ".hpp": true, ".cs": true, ".rb": true, ".php": true,
}

// Token is one lexical token and the 1-based line it starts on.
type Token struct {
	Text string
	Line int
}

// Tokenize splits source into identifiers/keywords, numbers, string literals
// (one token each) and single punctuation runes. Whitespace and //, # and
// /* */ comments are skipped.
func Tokenize(src []byte) []Token { return tokenize(src, false) }

// Comments returns the comments of src as the tokenizer sees them: one
// Token per //, # or /* */ comment, with its markers and the line it starts
// on. Text inside string literals is not a comment. For a .rs path, a
// lifetime tick does not open a character literal.
func Comments(src []byte, path string) []Token {
	var out []Token
	lex(src, isRust(path), func(Token) {}, func(c Token) { out = append(out, c) })
	return out
}

func isRust(name string) bool { return strings.EqualFold(path.Ext(name), ".rs") }

// tokenize is Tokenize; with rustLifetimes, a ' that starts a lifetime is a
// plain punctuation token instead of opening a character literal.
func tokenize(src []byte, rustLifetimes bool) []Token {
	var toks []Token
	lex(src, rustLifetimes, func(t Token) { toks = append(toks, t) }, func(Token) {})
	return toks
}

// lex walks src once, passing each token to tok and each comment to comment.
func lex(src []byte, rustLifetimes bool, tok, comment func(Token)) {
	s := string(src)
	line := 1
	for i := 0; i < len(s); {
		r, w := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '\n':
			line++
			i += w
		case unicode.IsSpace(r):
			i += w
		case r == '#' || strings.HasPrefix(s[i:], "//"):
			start := i
			for i < len(s) && s[i] != '\n' {
				i++
			}
			comment(Token{s[start:i], line})
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			stop := len(s)
			if end >= 0 {
				stop = i + 2 + end + 2
			}
			comment(Token{s[i:stop], line})
			line += strings.Count(s[i:stop], "\n")
			i = stop
		case r == '"' || r == '\'' || r == '`':
			j := quoteEnd(s, i, rustLifetimes)
			if j == i+1 {
				// Not a string: a lifetime tick or an unterminated quote.
				tok(Token{s[i : i+1], line})
				i++
				continue
			}
			tok(Token{s[i:j], line})
			line += strings.Count(s[i:j], "\n")
			i = j
		case isWordRune(r):
			j := i
			for j < len(s) {
				c, cw := utf8.DecodeRuneInString(s[j:])
				if !isWordRune(c) {
					break
				}
				j += cw
			}
			tok(Token{s[i:j], line})
			i = j
		default:
			tok(Token{s[i : i+w], line})
			i += w
		}
	}
}

// quoteEnd returns the end of the string literal starting at s[i], or i+1
// when the quote does not open one. Only backtick and triple-quoted strings
// may span lines; "..." and '...' end at an unescaped newline (unterminated
// means not a string). With rustLifetimes, a ' directly followed by an identifier that is
// not closed by ' right after it is a lifetime, not a string.
func quoteEnd(s string, i int, rustLifetimes bool) int {
	q := s[i]
	if q != '`' && strings.HasPrefix(s[i:], strings.Repeat(string(q), 3)) {
		if e := strings.Index(s[i+3:], s[i:i+3]); e >= 0 {
			return i + 3 + e + 3
		}
		return i + 1
	}
	if rustLifetimes && q == '\'' && i+1 < len(s) && isWordRune(rune(s[i+1])) {
		j := i + 1
		for j < len(s) && isWordRune(rune(s[j])) {
			j++
		}
		if j >= len(s) || s[j] != '\'' {
			return i + 1
		}
	}
	for j := i + 1; j < len(s); j++ {
		switch {
		case s[j] == q:
			return j + 1
		case s[j] == '\\' && q != '`' && j+1 < len(s) && s[j+1] != '\n':
			j++
		case s[j] == '\n' && q != '`':
			return i + 1
		}
	}
	if q == '`' {
		return len(s)
	}
	return i + 1
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// SourceFile reports whether p has a known source extension and matches none
// of the ignore globs. See globMatch for the glob syntax.
func SourceFile(p string, ignore []string) bool {
	p = filepath.ToSlash(p)
	return sourceExts[strings.ToLower(path.Ext(p))] && !Ignored(p, ignore)
}

// Ignored reports whether the slash path p matches one of the globs (see
// globMatch).
func Ignored(p string, globs []string) bool {
	p = filepath.ToSlash(p)
	for _, g := range globs {
		if globMatch(g, p) {
			return true
		}
	}
	return false
}

// globMatch matches a slash path against a pattern anchored at the root.
// Each segment is matched with path.Match; a segment equal to "**" matches
// any number of path segments, including zero.
func globMatch(pattern, p string) bool {
	return matchSegs(strings.Split(pattern, "/"), strings.Split(p, "/"))
}

func matchSegs(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			rest := pat[1:]
			for i := 0; i <= len(segs); i++ {
				if matchSegs(rest, segs[i:]) {
					return true
				}
			}
			return false
		}
		if len(segs) == 0 {
			return false
		}
		if ok, err := path.Match(pat[0], segs[0]); err != nil || !ok {
			return false
		}
		pat, segs = pat[1:], segs[1:]
	}
	return len(segs) == 0
}

// Block is a maximal run of duplicated tokens that is new in the change.
type Block struct {
	File        string
	Line        int
	EndLine     int
	Tokens      int
	Fingerprint string
	OtherFile   string
	OtherLine   int
}

type occurrence struct {
	file  string
	start int
}

type dupFile struct {
	toks   []Token
	hashes []uint64 // hash of the window starting at each index
}

func loadDupFiles(files map[string][]byte, minTokens int) map[string]*dupFile {
	out := make(map[string]*dupFile, len(files))
	for name, src := range files {
		if len(src) > maxDupFileSize || !utf8.Valid(src) {
			continue
		}
		toks := tokenize(src, isRust(name))
		f := &dupFile{toks: toks}
		for i := 0; i+minTokens <= len(toks); i++ {
			f.hashes = append(f.hashes, windowHash(toks[i:i+minTokens]))
		}
		out[name] = f
	}
	return out
}

func windowHash(w []Token) uint64 {
	h := fnv.New64a()
	for _, t := range w {
		h.Write([]byte(t.Text))
		h.Write([]byte{0})
	}
	return h.Sum64()
}

// occurrences groups window positions by hash, in sorted file order.
func occurrences(files map[string]*dupFile) map[uint64][]occurrence {
	occ := map[uint64][]occurrence{}
	for _, n := range sortedNames(files) {
		for i, h := range files[n].hashes {
			occ[h] = append(occ[h], occurrence{n, i})
		}
	}
	return occ
}

// countOcc counts occurrences; two in the same file count separately only if
// their starts are at least minTokens apart (positions are in ascending order
// per file).
func countOcc(occs []occurrence, minTokens int) int {
	n := 0
	lastFile, lastStart := "", 0
	for _, o := range occs {
		if n > 0 && o.file == lastFile && o.start-lastStart < minTokens {
			continue
		}
		n++
		lastFile, lastStart = o.file, o.start
	}
	return n
}

// NewDuplicates finds blocks of at least minTokens duplicated tokens that the
// change introduced. A window of minTokens tokens is newly duplicated when
// its current count is at least 2 and exceeds its count at the base. A
// maximal run of duplicated tokens in a file is reported as a block when it
// touches a changed line and holds a newly duplicated window. Files that are
// not valid UTF-8 or exceed 1 MiB are skipped. Output is sorted by file and
// line.
func NewDuplicates(cur, base map[string][]byte, changed map[string][]int, minTokens int) []Block {
	if minTokens <= 0 {
		return nil
	}
	curFiles := loadDupFiles(cur, minTokens)
	curOcc := occurrences(curFiles)
	curCount := countAll(curOcc, minTokens)
	baseCount := countAll(occurrences(loadDupFiles(base, minTokens)), minTokens)

	var blocks []Block
	for _, name := range sortedNames(curFiles) {
		f := curFiles[name]
		fresh := make([]bool, len(f.hashes))
		for i, h := range f.hashes {
			if c := curCount[h]; c >= 2 {
				fresh[i] = baseCount[h] < c
			}
		}
		changedSet := map[int]bool{}
		for _, l := range changed[name] {
			changedSet[l] = true
		}
		for _, run := range dupRuns(f, curCount, minTokens) {
			if b, ok := buildBlock(name, f, run[0], run[1], fresh, changedSet, curFiles, curOcc, minTokens); ok {
				blocks = append(blocks, b)
			}
		}
	}
	sortBlocks(blocks)
	return blocks
}

// AllDuplicates finds every block of at least minTokens duplicated tokens
// across files, with NewDuplicates' windowing and no base. Each maximal run
// of duplicated tokens is reported from its file when one of its windows
// occurs again later in path order (in a later file, or further on in the
// same file at least minTokens tokens away). Other is the first such later
// occurrence, so a pair is reported once, from its first location, and n
// copies of a block give n-1 blocks. Files that are not valid UTF-8 or
// exceed 1 MiB are skipped. Output is sorted by file and line.
func AllDuplicates(files map[string][]byte, minTokens int) []Block {
	if minTokens <= 0 {
		return nil
	}
	loaded := loadDupFiles(files, minTokens)
	occ := occurrences(loaded)
	count := countAll(occ, minTokens)
	var blocks []Block
	for _, name := range sortedNames(loaded) {
		f := loaded[name]
		for _, run := range dupRuns(f, count, minTokens) {
			start, end := run[0], run[1]
			for i := start; i+minTokens <= end; i++ {
				o, ok := laterOccurrence(occ[f.hashes[i]], name, i, minTokens)
				if !ok {
					continue
				}
				blocks = append(blocks, Block{
					File: name, Line: f.toks[start].Line, EndLine: f.toks[end-1].Line, Tokens: end - start,
					Fingerprint: blockPrint(f.toks[start:end]),
					OtherFile:   o.file, OtherLine: loaded[o.file].toks[o.start].Line,
				})
				break
			}
		}
	}
	sortBlocks(blocks)
	return blocks
}

// laterOccurrence returns the first occurrence after name:start in (file,
// position) order that does not overlap it.
func laterOccurrence(occs []occurrence, name string, start, minTokens int) (occurrence, bool) {
	for _, o := range occs {
		if o.file > name || (o.file == name && o.start-start >= minTokens) {
			return o, true
		}
	}
	return occurrence{}, false
}

// countAll counts the occurrences of each window hash (see countOcc).
func countAll(occ map[uint64][]occurrence, minTokens int) map[uint64]int {
	out := make(map[uint64]int, len(occ))
	for h, o := range occ {
		out[h] = countOcc(o, minTokens)
	}
	return out
}

// dupRuns returns the maximal runs [start, end) of f's tokens covered by a
// window that occurs at least twice.
func dupRuns(f *dupFile, count map[uint64]int, minTokens int) [][2]int {
	if len(f.hashes) == 0 {
		return nil
	}
	dup := make([]bool, len(f.toks))
	for i, h := range f.hashes {
		if count[h] >= 2 {
			for k := i; k < i+minTokens; k++ {
				dup[k] = true
			}
		}
	}
	var runs [][2]int
	for start := 0; start < len(dup); {
		if !dup[start] {
			start++
			continue
		}
		end := start
		for end < len(dup) && dup[end] {
			end++
		}
		runs = append(runs, [2]int{start, end})
		start = end
	}
	return runs
}

func sortedNames(files map[string]*dupFile) []string {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func sortBlocks(blocks []Block) {
	sort.SliceStable(blocks, func(i, j int) bool {
		if blocks[i].File != blocks[j].File {
			return blocks[i].File < blocks[j].File
		}
		return blocks[i].Line < blocks[j].Line
	})
}

// blockPrint identifies a block by its token texts.
func blockPrint(toks []Token) string {
	parts := make([]string, 0, len(toks))
	for _, t := range toks {
		parts = append(parts, t.Text)
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// buildBlock turns the token run [start,end) into a Block when it touches a
// changed line and holds a newly duplicated window.
func buildBlock(name string, f *dupFile, start, end int, fresh []bool, changed map[int]bool, files map[string]*dupFile, curOcc map[uint64][]occurrence, minTokens int) (Block, bool) {
	touches := false
	for k := start; k < end; k++ {
		if changed[f.toks[k].Line] {
			touches = true
			break
		}
	}
	if !touches {
		return Block{}, false
	}
	b := Block{File: name, Line: f.toks[start].Line, EndLine: f.toks[end-1].Line, Tokens: end - start}
	found := false
	for i := start; i+minTokens <= end; i++ {
		if !fresh[i] {
			continue
		}
		found = true
		if b.OtherFile == "" {
			b.OtherFile, b.OtherLine = otherLocation(files, name, i, f.hashes[i], curOcc, minTokens)
		}
	}
	if !found {
		return Block{}, false
	}
	b.Fingerprint = blockPrint(f.toks[start:end])
	return b, true
}

// otherLocation returns another occurrence of the window at name:start,
// preferring a different file, else the same file at a non-overlapping
// position. It returns zero values when there is none.
func otherLocation(files map[string]*dupFile, name string, start int, h uint64, curOcc map[uint64][]occurrence, minTokens int) (string, int) {
	var same *occurrence
	for i, o := range curOcc[h] {
		if o.file != name {
			return o.file, files[o.file].toks[o.start].Line
		}
		if same == nil && abs(o.start-start) >= minTokens {
			same = &curOcc[h][i]
		}
	}
	if same != nil {
		return same.file, files[same.file].toks[same.start].Line
	}
	return "", 0
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
