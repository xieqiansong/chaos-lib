package datacache

import (
	"chaos-go/internal/framework/crud"
	"chaos-go/internal/framework/web"
)

var dataCacheOpts = crud.Opts[DataCache]{

	Searchable: []string{"category", "key", "data_type"},
	Sortable:   []string{"id", "value_len", "created_at"},
}

func RegisterV1(rg *web.RouterGroup) {
	crud.RegisterActions[DataCache](rg, "data-caches", dataCacheOpts, nil)
}
