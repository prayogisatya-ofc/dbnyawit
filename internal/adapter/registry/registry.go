// Package registry is the only place that knows every concrete adapter.
package registry

import (
	"dbnyawit/internal/adapter"
	"dbnyawit/internal/adapter/mssql"
	"dbnyawit/internal/adapter/mysql"
	"dbnyawit/internal/domain"
)

func For(e domain.Engine) (adapter.Adapter, error) {
	switch e {
	case domain.MySQL, domain.MariaDB:
		return mysql.New(e), nil
	case domain.SQLServer:
		return mssql.New(), nil
	}
	return nil, domain.NewError(domain.CodeValidation, "Jenis database %q tidak dikenal", e)
}
