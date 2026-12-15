package handler

import (
	"github.com/gin-gonic/gin"

	"inventory-order-api/app/features/product/dto"
	"inventory-order-api/app/features/product/usecase"
	commondto "inventory-order-api/common/dto"
	"inventory-order-api/common/handler/api"
	"inventory-order-api/common/query"
	"inventory-order-api/common/validator"
	"inventory-order-api/internal/entity"
)

type Handler interface {
	List(c *gin.Context)
	Get(c *gin.Context)
	Create(c *gin.Context)
	Update(c *gin.Context)
	Delete(c *gin.Context)
}

type handler struct{ uc usecase.Usecase }

func New(uc usecase.Usecase) Handler { return &handler{uc: uc} }

// Columns carry the table alias because the list query joins categories.
var sortFields = query.SortSpec{
	Allowed: map[string]string{
		"name": "p.name", "sku": "p.sku", "price": "p.price", "stock": "p.stock", "created_at": "p.created_at",
	},
	DefaultField: "created_at",
	DefaultDesc:  true,
}

// List GET /api/master/v1/products?search=&category_id=&is_active=&min_price=&max_price=&in_stock=&sort_by=&sort_order=&page=&limit=
func (h *handler) List(c *gin.Context) {
	p := query.NewParser(c.Request.URL.Query())
	f := entity.ProductFilter{
		Search:     p.Search(),
		CategoryID: p.OptionalID("category_id"),
		IsActive:   p.OptionalBool("is_active"),
		MinPrice:   p.OptionalInt64("min_price", 0),
		MaxPrice:   p.OptionalInt64("max_price", 0),
		InStock:    p.OptionalBool("in_stock"),
		Sort:       p.Sort(sortFields),
		Page:       p.Page(),
	}
	if f.MinPrice != nil && f.MaxPrice != nil && *f.MinPrice > *f.MaxPrice {
		p.Conflict("min_price", "must be less than or equal to max_price")
	}
	if err := p.Err(); err != nil {
		api.Error(c, err)
		return
	}
	items, total, err := h.uc.List(c.Request.Context(), f)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "products retrieved", commondto.ListData[dto.ProductResponse]{
		Items:      dto.NewProductResponses(items),
		Pagination: commondto.NewPagination(total, f.Page.Page, f.Page.Limit),
	})
}

// Get GET /api/master/v1/products/:id
func (h *handler) Get(c *gin.Context) {
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return
	}
	p, err := h.uc.Get(c.Request.Context(), id)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "product retrieved", dto.NewProductResponse(p))
}

// Create POST /api/master/v1/products
func (h *handler) Create(c *gin.Context) {
	var req dto.ProductRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	p, err := h.uc.Create(c.Request.Context(), req.ToWrite())
	if err != nil {
		api.Error(c, err)
		return
	}
	api.Created(c, "product created", dto.NewProductResponse(p))
}

// Update PUT /api/master/v1/products/:id (is_active omitted = unchanged)
func (h *handler) Update(c *gin.Context) {
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return
	}
	var req dto.ProductRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	p, err := h.uc.Update(c.Request.Context(), id, req.ToWrite())
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "product updated", dto.NewProductResponse(p))
}

// Delete DELETE /api/master/v1/products/:id
func (h *handler) Delete(c *gin.Context) {
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return
	}
	if err := h.uc.Delete(c.Request.Context(), id); err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "product deleted", nil)
}
