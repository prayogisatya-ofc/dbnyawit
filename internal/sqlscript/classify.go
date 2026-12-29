package sqlscript

import (
	"strings"

	"dbnyawit/internal/domain"
)

type Class string

const (
	Read        Class = "read"
	Session     Class = "session"     // USE, SET, DECLARE…
	Transaction Class = "transaction" // BEGIN, COMMIT, ROLLBACK
	Write       Class = "write"
	DDL         Class = "ddl"
	Unknown     Class = "unknown" // cannot be proven safe
)

type Info struct {
	Class Class
	// Destructive explains why the statement needs confirmation; empty if it does not.
	Destructive string
	// Single is true when the unit is certainly one read statement, so its
	// remaining rows can be abandoned without skipping other work.
	Single bool
	// Verb is the main keyword.
	Verb string
	// Reason explains an Unknown class.
	Reason string
}

// AllowedReadOnly reports whether the unit may run on a read-only connection.
// Anything not proven safe is denied.
func (i Info) AllowedReadOnly() bool {
	return i.Class == Read || i.Class == Session || i.Class == Transaction
}

// Classify inspects one unit. It is a guard against mistakes, not a security
// boundary: functions and procedures can hide side effects.
func Classify(src string, d domain.Dialect) Info {
	toks := significant(src, d)
	if len(toks) == 0 {
		return Info{Class: Session}
	}
	for _, t := range toks {
		if t.kind == tBad {
			return Info{Class: Unknown, Reason: t.what + " tidak ditutup"}
		}
	}
	if d == domain.DialectTSQL {
		return classifyTSQL(src, toks)
	}
	return classifyMySQL(src, toks)
}

// topWords returns the words outside parentheses.
func topWords(src string, toks []token) []string {
	depth := 0
	var out []string
	for _, t := range toks {
		switch {
		case t.is(src, '('):
			depth++
		case t.is(src, ')'):
			depth--
		case depth <= 0 && t.kind == tWord:
			out = append(out, t.word(src))
		}
	}
	return out
}

func destructive(verb string, top []string) string {
	switch verb {
	case "DROP":
		what := "sebuah objek"
		if len(top) > 1 {
			what = strings.ToLower(top[1])
		}
		return "DROP menghapus permanen " + what
	case "TRUNCATE":
		return "TRUNCATE menghapus semua baris di tabel"
	case "DELETE", "UPDATE":
		if !contains(top, "WHERE") && !contains(top, "JOIN") && !contains(top, "LIMIT") && !contains(top, "TOP") {
			return verb + " tanpa WHERE kena ke semua baris di tabel"
		}
	case "ALTER":
		if contains(top, "DROP") {
			return "ALTER … DROP menghapus permanen sebagian objek"
		}
	}
	return ""
}

func classifyMySQL(src string, toks []token) Info {
	for i, t := range toks {
		if t.kind == tExecComment {
			return Info{Class: Unknown, Reason: "berisi komentar yang bisa dijalankan (/*! … */)"}
		}
		if t.is(src, ';') && i < len(toks)-1 {
			return Info{Class: Unknown, Reason: "berisi lebih dari satu perintah"}
		}
	}
	i := 0
	for i < len(toks) && toks[i].is(src, '(') {
		i++
	}
	if i == len(toks) {
		return Info{Class: Unknown, Reason: "perintah tidak dikenali"}
	}
	verb := toks[i].word(src)
	top := topWords(src, toks)
	var all []string
	for _, t := range toks {
		if w := t.word(src); w != "" {
			all = append(all, w)
		}
	}
	if verb == "WITH" {
		for _, w := range top[1:] {
			if w == "SELECT" || w == "UPDATE" || w == "DELETE" || w == "INSERT" || w == "REPLACE" {
				verb = w
				break
			}
		}
	}
	info := Info{Verb: verb, Destructive: destructive(verb, top)}
	read := func() Info {
		if contains(all, "INTO") {
			return Info{Class: Unknown, Verb: verb, Reason: "SELECT … INTO menulis ke file atau variabel"}
		}
		for i := 0; i+1 < len(all); i++ {
			if all[i] == "FOR" && all[i+1] == "UPDATE" {
				return Info{Class: Unknown, Verb: verb, Reason: "FOR UPDATE mengunci baris untuk ditulis"}
			}
		}
		info.Class, info.Single = Read, true
		return info
	}
	switch verb {
	case "SELECT", "TABLE", "VALUES":
		return read()
	case "SHOW", "HELP", "CHECKSUM":
		info.Class, info.Single = Read, true
	case "EXPLAIN", "DESC", "DESCRIBE", "ANALYZE":
		// EXPLAIN ANALYZE and MariaDB ANALYZE run the statement.
		executes := verb == "ANALYZE" || contains(all, "ANALYZE")
		if verb == "ANALYZE" && len(all) > 1 && (all[1] == "TABLE" || all[1] == "LOCAL" || all[1] == "NO_WRITE_TO_BINLOG") {
			info.Class = Write
			return info
		}
		if executes {
			for _, w := range all {
				if w == "INSERT" || w == "UPDATE" || w == "DELETE" || w == "REPLACE" {
					info.Class = Write
					return info
				}
			}
		}
		return read()
	case "USE":
		info.Class = Session
	case "SET":
		info.Class = Session
		// GLOBAL and PERSIST change the server; TRANSACTION could lift the
		// read-only session that protects this connection.
		for _, w := range all[1:] {
			u := strings.TrimLeft(w, "@")
			if u == "GLOBAL" || u == "PERSIST" || u == "PERSIST_ONLY" || u == "PASSWORD" || u == "TRANSACTION" || u == "ROLE" || u == "DEFAULT" ||
				strings.HasPrefix(u, "TRANSACTION_") || strings.HasPrefix(u, "TX_") || u == "STATEMENT" {
				info.Class, info.Reason = Unknown, "SET "+u+" mengubah lebih dari sekadar preferensi sesi"
			}
		}
	case "BEGIN", "START", "COMMIT", "ROLLBACK", "SAVEPOINT", "RELEASE":
		info.Class = Transaction
		if contains(all, "WRITE") || (verb == "START" && !contains(all, "TRANSACTION")) {
			info.Class, info.Reason = Unknown, "meminta akses tulis"
		}
	case "INSERT", "UPDATE", "DELETE", "REPLACE", "LOAD", "IMPORT":
		info.Class = Write
	case "CREATE", "ALTER", "DROP", "TRUNCATE", "RENAME", "GRANT", "REVOKE", "OPTIMIZE", "REPAIR", "INSTALL", "UNINSTALL":
		info.Class = DDL
	default:
		info.Class, info.Reason = Unknown, "efek samping "+orStatement(verb)+" tidak bisa dipastikan"
	}
	return info
}

func orStatement(v string) string {
	if v == "" {
		return "perintah ini"
	}
	return v
}

// Any of these words, unquoted, makes a T-SQL batch not provably read-only.
// Most are reserved, so they cannot be plain column names.
var tsqlWrites = map[string]Class{
	"INSERT": Write, "UPDATE": Write, "DELETE": Write, "MERGE": Write, "BULK": Write, "WRITETEXT": Write, "UPDATETEXT": Write,
	"CREATE": DDL, "ALTER": DDL, "DROP": DDL, "TRUNCATE": DDL, "GRANT": DDL, "REVOKE": DDL, "DENY": DDL, "TRIGGER": DDL,
	"INTO": Unknown, "EXEC": Unknown, "EXECUTE": Unknown, "OPENROWSET": Unknown, "OPENQUERY": Unknown, "OPENDATASOURCE": Unknown,
	"DBCC": Unknown, "RECONFIGURE": Unknown, "SHUTDOWN": Unknown, "KILL": Unknown, "BACKUP": Unknown, "RESTORE": Unknown,
	"RECEIVE": Unknown, "CONVERSATION": Unknown, "CHECKPOINT": Unknown, "SETUSER": Unknown, "REVERT": Unknown, "LOAD": Unknown,
}

func classifyTSQL(src string, toks []token) Info {
	top := topWords(src, toks)
	first := toks[0].word(src)
	info := Info{Verb: first, Class: Unknown}
	hasSemi, selects := false, 0
	worst := Class("")
	depth := 0
	for i, t := range toks {
		if t.is(src, ';') && i < len(toks)-1 {
			hasSemi = true
		}
		if t.is(src, '(') {
			depth++
		} else if t.is(src, ')') {
			depth--
		}
		w := t.word(src)
		if w == "" {
			continue
		}
		next := ""
		if i+1 < len(toks) {
			next = toks[i+1].word(src)
		}
		if w == "SELECT" && depth <= 0 {
			selects++
		}
		if w == "NEXT" && next == "VALUE" {
			info.Reason, worst = "NEXT VALUE FOR memajukan sequence", Unknown
			continue
		}
		c, bad := tsqlWrites[w]
		if !bad || (w == "MERGE" && (next == "JOIN" || next == "UNION")) {
			continue
		}
		// A qualified name such as t.[into] is quoted; x.load is a plain column.
		if i > 0 && toks[i-1].is(src, '.') {
			continue
		}
		if worst == "" || worst == Unknown {
			worst = c
			if info.Verb != w && c != Unknown {
				info.Verb = w
			}
			info.Reason = "berisi " + w
		}
		// ON DELETE CASCADE, WHEN MATCHED THEN DELETE and module bodies are not
		// standalone DELETE/UPDATE statements.
		prev := ""
		if i > 0 {
			prev = toks[i-1].word(src)
		}
		if info.Destructive == "" && prev != "ON" && prev != "THEN" && prev != "GRANT" && prev != "DENY" && prev != "REVOKE" && !isRoutine(top) {
			info.Destructive = destructive(w, stmtWords(src, toks[i:]))
		}
	}
	switch {
	case worst != "":
		info.Class = worst
	case first == "SELECT" || (first == "" && toks[0].is(src, '(')):
		info.Class = Read
		info.Single = !hasSemi && selects <= 1 && !hasOther(top)
	case first == "WITH":
		info.Class = Read
		info.Single = !hasSemi && selects <= 1 && !hasOther(top[1:])
	case first == "USE" || first == "SET" || first == "DECLARE" || first == "PRINT" || first == "IF" || first == "WAITFOR":
		info.Class = Session
		if selects > 0 {
			info.Class = Read
		}
	case first == "BEGIN" || first == "COMMIT" || first == "ROLLBACK" || first == "SAVE":
		info.Class = Transaction
	default:
		// A batch may start with a bare procedure name.
		info.Reason = "efek samping " + orStatement(first) + " tidak bisa dipastikan"
	}
	return info
}

func hasOther(top []string) bool {
	for i, w := range top {
		if i > 0 && tsqlStarters[w] && w != "SELECT" && w != "WITH" && w != "FETCH" { // OFFSET … FETCH
			return true
		}
	}
	return false
}

// stmtWords returns the top-level words of the statement starting at toks[0].
func stmtWords(src string, toks []token) []string {
	depth := 0
	for i, t := range toks {
		if t.is(src, '(') {
			depth++
		} else if t.is(src, ')') {
			depth--
		}
		w := t.word(src)
		if i > 0 && depth <= 0 && (t.is(src, ';') || (t.firstOnLn && tsqlStarters[w] && w != "SET" && w != "WITH")) {
			return topWords(src, toks[:i])
		}
	}
	return topWords(src, toks)
}
