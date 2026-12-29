// Package domain holds the types shared by adapters, services and the UI bridge.
package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Engine string

const (
	MySQL     Engine = "mysql"
	MariaDB   Engine = "mariadb"
	SQLServer Engine = "sqlserver"
)

// Dialect groups engines that share SQL syntax.
type Dialect string

const (
	DialectMySQL Dialect = "mysql"
	DialectTSQL  Dialect = "tsql"
)

func (e Engine) Dialect() Dialect {
	if e == SQLServer {
		return DialectTSQL
	}
	return DialectMySQL
}

func (e Engine) Valid() bool { return e == MySQL || e == MariaDB || e == SQLServer }

type Environment string

const (
	EnvDevelopment Environment = "development"
	EnvStaging     Environment = "staging"
	EnvProduction  Environment = "production"
	EnvCustom      Environment = "custom"
)

// TLSMode is the transport policy of one profile. There is no automatic
// downgrade between modes: a failure in one mode is always reported.
type TLSMode string

const (
	TLSVerify   TLSMode = "verify"   // encrypted, certificate and host name validated (default)
	TLSInsecure TLSMode = "insecure" // encrypted, certificate not validated (explicit exception)
	TLSDisabled TLSMode = "disabled" // plaintext (explicit exception)
)

// TLSCompat widens what is accepted from old servers. Certificates are still
// validated. It is an explicit, per-profile choice and never automatic.
type TLSCompat string

const (
	TLSModern TLSCompat = ""      // TLS 1.2+ with forward secrecy (default)
	TLSRSA    TLSCompat = "rsa"   // TLS 1.2 with static RSA key exchange (MySQL 5.7)
	TLS10     TLSCompat = "tls10" // TLS 1.0+ and old ciphers (unpatched SQL Server 2014)
)

// SSHAuth is how to log in to the SSH server.
type SSHAuth string

const (
	SSHPassword SSHAuth = "password"
	SSHKey      SSHAuth = "key"
)

type Profile struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Group  string `json:"group"`
	Engine Engine `json:"engine"`
	Host   string `json:"host"`
	// Instance is a named SQL Server instance; its port is asked from the SQL
	// Server Browser service and Port is ignored.
	Instance        string      `json:"instance"`
	Port            int         `json:"port"`
	Database        string      `json:"database"`
	User            string      `json:"user"`
	SavePassword    bool        `json:"savePassword"`
	Environment     Environment `json:"environment"`
	EnvironmentName string      `json:"environmentName"` // label when Environment is custom
	Color           string      `json:"color"`
	ReadOnly        bool        `json:"readOnly"`
	TLSMode         TLSMode     `json:"tlsMode"`
	TLSCompat       TLSCompat   `json:"tlsCompat"`
	TLSCAFile       string      `json:"tlsCaFile"`
	TLSServerName   string      `json:"tlsServerName"`
	ConnectTimeout  int         `json:"connectTimeout"` // seconds
	QueryTimeout    int         `json:"queryTimeout"`   // seconds, 0 = none
	MaxConns        int         `json:"maxConns"`
	LastUsed        string      `json:"lastUsed"`
	// SSHHost is empty without a tunnel.
	SSHHost    string  `json:"sshHost"`
	SSHPort    int     `json:"sshPort"`
	SSHUser    string  `json:"sshUser"`
	SSHAuth    SSHAuth `json:"sshAuth"`
	SSHKeyFile string  `json:"sshKeyFile"`
}

// Normalize fills safe defaults.
func (p *Profile) Normalize() {
	p.Name, p.Host, p.Group = strings.TrimSpace(p.Name), strings.TrimSpace(p.Host), strings.TrimSpace(p.Group)
	p.Instance = strings.TrimSpace(p.Instance)
	if p.Engine != SQLServer {
		p.Instance = ""
	}
	if p.Port == 0 {
		p.Port = 3306
		if p.Engine == SQLServer {
			p.Port = 1433
		}
	}
	if p.TLSMode == "" {
		p.TLSMode = TLSVerify
	}
	if p.Environment == "" {
		p.Environment = EnvDevelopment
	}
	if p.ConnectTimeout == 0 {
		p.ConnectTimeout = 10
	}
	p.SSHHost = strings.TrimSpace(p.SSHHost)
	if p.SSHPort == 0 {
		p.SSHPort = 22
	}
	if p.SSHAuth == "" {
		p.SSHAuth = SSHPassword
	}
	if p.MaxConns == 0 {
		p.MaxConns = 5
	}
}

func (p Profile) Validate() error {
	bad := func(f string, a ...any) error { return NewError(CodeValidation, f, a...) }
	switch {
	case p.Name == "":
		return bad("Nama profil wajib diisi")
	case !p.Engine.Valid():
		return bad("Jenis database %q tidak dikenal", p.Engine)
	case p.Host == "":
		return bad("Host wajib diisi")
	case strings.ContainsAny(p.Host, " /?#@\r\n\t"):
		return bad("Host berisi karakter yang tidak valid")
	case strings.ContainsAny(p.Instance, " \\/?#@;,\r\n\t") || len(p.Instance) > 16:
		return bad("Nama instance berisi karakter yang tidak valid")
	case p.Instance != "" && p.SSHHost != "":
		return bad("Named instance tidak bisa dicari lewat SSH. Isi portnya saja.")
	case p.Port < 1 || p.Port > 65535:
		return bad("Port harus antara 1 dan 65535")
	case p.User == "":
		return bad("User wajib diisi")
	case p.TLSMode != TLSVerify && p.TLSMode != TLSInsecure && p.TLSMode != TLSDisabled:
		return bad("Mode TLS %q tidak dikenal", p.TLSMode)
	case p.TLSCompat != TLSModern && p.TLSCompat != TLSRSA && p.TLSCompat != TLS10:
		return bad("Kompatibilitas TLS %q tidak dikenal", p.TLSCompat)
	case p.Environment != EnvDevelopment && p.Environment != EnvStaging && p.Environment != EnvProduction && p.Environment != EnvCustom:
		return bad("Lingkungan %q tidak dikenal", p.Environment)
	case p.ConnectTimeout < 1 || p.ConnectTimeout > 300:
		return bad("Batas waktu menyambung harus antara 1 dan 300 detik")
	case p.QueryTimeout < 0 || p.QueryTimeout > 86400:
		return bad("Batas waktu query harus antara 0 dan 86400 detik")
	case strings.ContainsAny(p.SSHHost, " /?#@\r\n\t"):
		return bad("Host SSH berisi karakter yang tidak valid")
	case p.SSHPort < 1 || p.SSHPort > 65535:
		return bad("Port SSH harus antara 1 dan 65535")
	case p.SSHHost != "" && p.SSHUser == "":
		return bad("User SSH wajib diisi")
	case p.SSHAuth != SSHPassword && p.SSHAuth != SSHKey:
		return bad("Cara login SSH %q tidak dikenal", p.SSHAuth)
	case p.SSHHost != "" && p.SSHAuth == SSHKey && p.SSHKeyFile == "":
		return bad("Pilih file kunci SSH")
	case p.MaxConns < 2 || p.MaxConns > 50:
		return bad("Maksimal koneksi harus antara 2 dan 50")
	}
	return nil
}

// Capabilities tells the UI what the connected server supports, so that the
// UI never branches on engine names.
type Capabilities struct {
	Schemas          bool    `json:"schemas"`        // database → schema → object
	Dialect          Dialect `json:"dialect"`        //
	ServerReadOnly   bool    `json:"serverReadOnly"` // read-only is also enforced by the server session
	TransactionState bool    `json:"transactionState"`
	Routines         bool    `json:"routines"`
}

type ServerInfo struct {
	Engine       Engine       `json:"engine"` // detected, not the profile label
	Version      string       `json:"version"`
	Product      string       `json:"product"`
	User         string       `json:"user"`
	Database     string       `json:"database"`
	Encrypted    bool         `json:"encrypted"`
	Cipher       string       `json:"cipher"`
	Capabilities Capabilities `json:"capabilities"`
}

// ---- values ----

type Kind string

const (
	KindInteger  Kind = "integer"
	KindDecimal  Kind = "decimal"
	KindFloat    Kind = "float"
	KindBool     Kind = "bool"
	KindText     Kind = "text"
	KindJSON     Kind = "json"
	KindBinary   Kind = "binary"
	KindDateTime Kind = "datetime"
	KindDate     Kind = "date"
	KindTime     Kind = "time"
	KindUUID     Kind = "uuid"
	KindUnknown  Kind = "unknown"
)

func (k Kind) Numeric() bool { return k == KindInteger || k == KindDecimal || k == KindFloat }

type ResultColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Kind Kind   `json:"kind"`
}

// Cell is a lossless textual value. Numbers are never sent as JSON numbers,
// so BIGINT and DECIMAL survive the trip to JavaScript. Binary is "0x…" hex.
//
// JSON form: null for SQL NULL, "text" for a complete value and
// {"p":"prefix","n":size} for a shortened one.
type Cell struct {
	Null      bool
	Text      string
	Truncated bool
	Size      int // full size: bytes for binary, UTF-8 bytes for text
}

func NullCell() Cell         { return Cell{Null: true} }
func TextCell(s string) Cell { return Cell{Text: s, Size: len(s)} }

func (c Cell) MarshalJSON() ([]byte, error) {
	if c.Null {
		return []byte("null"), nil
	}
	if c.Truncated {
		return json.Marshal(struct {
			P string `json:"p"`
			N int    `json:"n"`
		}{c.Text, c.Size})
	}
	return json.Marshal(c.Text)
}

// Mem is the approximate memory held by the cell.
func (c Cell) Mem() int { return len(c.Text) + 48 }

// ---- metadata ----

type ObjectKind string

const (
	ObjTable     ObjectKind = "table"
	ObjView      ObjectKind = "view"
	ObjProcedure ObjectKind = "procedure"
	ObjFunction  ObjectKind = "function"
)

type ObjectRef struct {
	Database string     `json:"database"`
	Schema   string     `json:"schema"` // empty for MySQL/MariaDB
	Name     string     `json:"name"`
	Kind     ObjectKind `json:"kind"`
}

func (o ObjectRef) String() string {
	if o.Schema != "" {
		return o.Database + "." + o.Schema + "." + o.Name
	}
	return o.Database + "." + o.Name
}

type Object struct {
	Name    string     `json:"name"`
	Kind    ObjectKind `json:"kind"`
	Comment string     `json:"comment"`
}

type Column struct {
	Name      string  `json:"name"`
	Ordinal   int     `json:"ordinal"`
	Type      string  `json:"type"`     // full type, e.g. decimal(38,10)
	BaseType  string  `json:"baseType"` // e.g. decimal
	Kind      Kind    `json:"kind"`
	Length    int64   `json:"length"` // -1 = max, 0 = n/a
	Prec      int     `json:"precision"`
	Scale     int     `json:"scale"`
	Nullable  bool    `json:"nullable"`
	Default   *string `json:"default"`
	Identity  bool    `json:"identity"` // auto_increment / identity
	Computed  bool    `json:"computed"`
	Comment   string  `json:"comment"`
	Collation string  `json:"collation"` // of text columns, else empty
	Locked    string  `json:"locked"`    // why the grid cannot write it, or empty
	// Matchable says that a value shown in the grid finds exactly the same value
	// again, so the user may choose the column to tell rows apart.
	Matchable bool `json:"matchable"`
}

// Lock explains why a column cannot be written through the grid.
func (c Column) Lock() string {
	switch {
	case c.Computed:
		return "dihitung otomatis oleh server"
	case c.BaseType == "timestamp" && c.Kind == KindBinary, c.BaseType == "rowversion":
		return "berisi versi baris"
	case c.Identity:
		return "diisi otomatis oleh server"
	case c.Kind == KindUnknown:
		return "punya tipe yang tidak bisa diubah di sini"
	}
	return ""
}

type Index struct {
	Name     string   `json:"name"`
	Unique   bool     `json:"unique"`
	Primary  bool     `json:"primary"`
	Type     string   `json:"type"`
	Columns  []string `json:"columns"`
	Included []string `json:"included"`
	Partial  bool     `json:"partial"` // filtered, prefix or expression: not usable as row identity
}

type ForeignKey struct {
	Name       string   `json:"name"`
	Columns    []string `json:"columns"`
	RefSchema  string   `json:"refSchema"`
	RefTable   string   `json:"refTable"`
	RefColumns []string `json:"refColumns"`
	OnUpdate   string   `json:"onUpdate"`
	OnDelete   string   `json:"onDelete"`
}

// Relation is a foreign key seen from outside: From.Columns point to
// To.RefColumns.
type Relation struct {
	Name       string    `json:"name"`
	From       ObjectRef `json:"from"`
	Columns    []string  `json:"columns"`
	To         ObjectRef `json:"to"`
	RefColumns []string  `json:"refColumns"`
	OnDelete   string    `json:"onDelete"`
}

// Rule is a check constraint or a trigger.
type Rule struct {
	Name     string `json:"name"`
	Detail   string `json:"detail"` // the condition, or when the trigger fires
	Disabled bool   `json:"disabled"`
}

type Structure struct {
	Ref         ObjectRef    `json:"ref"`
	Columns     []Column     `json:"columns"`
	Indexes     []Index      `json:"indexes"`
	ForeignKeys []ForeignKey `json:"foreignKeys"`
	Checks      []Rule       `json:"checks"`
	Triggers    []Rule       `json:"triggers"`
	Key         []string     `json:"key"` // RowIdentity; empty when rows cannot be told apart
}

// Column returns the column with exactly this name.
func (s *Structure) Column(name string) (Column, bool) {
	for _, c := range s.Columns {
		if c.Name == name {
			return c, true
		}
	}
	return Column{}, false
}

// RowIdentity returns the columns that provably identify one row: the primary
// key, or else a complete unique index over NOT NULL columns.
func (s *Structure) RowIdentity() []string {
	var best []string
	for _, ix := range s.Indexes {
		if ix.Partial || !(ix.Unique || ix.Primary) || len(ix.Columns) == 0 {
			continue
		}
		if ix.Primary {
			return ix.Columns
		}
		ok := true
		for _, n := range ix.Columns {
			if c, found := s.Column(n); !found || c.Nullable {
				ok = false
			}
		}
		if ok && (best == nil || len(ix.Columns) < len(best)) {
			best = ix.Columns
		}
	}
	return best
}

// ---- errors ----

type Code string

const (
	CodeValidation   Code = "validation"
	CodeAuth         Code = "authentication"
	CodeNetwork      Code = "network"
	CodeTimeout      Code = "timeout"
	CodeTLS          Code = "tls"
	CodePermission   Code = "permission"
	CodeSQL          Code = "sql"
	CodeUnsupported  Code = "unsupported"
	CodeFileTooLarge Code = "file-too-large"
	CodeCancelled    Code = "cancelled"
	CodeUnknown      Code = "unknown-outcome"
	CodeReadOnly     Code = "read-only"
	CodeConfirm      Code = "confirmation-required"
	CodeConflict     Code = "conflict"
	CodeKeyNotUnique Code = "key-not-unique" // the columns a user chose as row key match several rows
	CodeGone         Code = "gone"           // kept in memory only, and dropped since
	CodePassword     Code = "password-required"
	CodeSSHPassword  Code = "ssh-password-required"
	CodeHostKey      Code = "ssh-host-unknown"
	CodeHostChanged  Code = "ssh-host-changed"
	CodeInternal     Code = "internal"
)

// Error is the only error type that crosses the bridge. Message must already
// be sanitized: no credentials and no DSN.
type Error struct {
	Code       Code   `json:"code"`
	Message    string `json:"message"`
	EngineCode int    `json:"engineCode,omitempty"`
	SQLState   string `json:"sqlState,omitempty"`
	Line       int    `json:"line,omitempty"`  // 1-based line in the submitted text
	Batch      int    `json:"batch,omitempty"` // 1-based statement/batch number
	Hint       string `json:"hint,omitempty"`
	// Help says in plain words what a server error means, see adapter.Explain.
	Help  string `json:"help,omitempty"`
	cause error
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.cause }

func NewError(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

func WrapError(code Code, cause error, format string, args ...any) *Error {
	e := NewError(code, format, args...)
	e.cause = cause
	return e
}

// AsError converts any error to *Error.
func AsError(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return WrapError(CodeInternal, err, "%s", err.Error())
}

func NowUTC() string { return time.Now().UTC().Format(time.RFC3339Nano) }
