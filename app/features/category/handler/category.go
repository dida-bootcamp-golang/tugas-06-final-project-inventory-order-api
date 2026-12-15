package handler

import (
	"github.com/gin-gonic/gin"

	"inventory-order-api/app/features/category/dto"
	commondto "inventory-order-api/common/dto"
	"inventory-order-api/common/handler/api"
	"inventory-order-api/common/query"
	"inventory-order-api/common/validator"
	"inventory-order-api/internal/entity"
)

// sortFields maps public sort_by values to columns. Nothing else can reach ORDER BY.
var sortFields = query.SortSpec{
	Allowed:      map[string]string{"name": "name", "created_at": "created_at", "updated_at": "updated_at"},
	DefaultField: "created_at",
	DefaultDesc:  true,
}

// List GET /api/master/v1/categories?search=&sort_by=&sort_order=&page=&limit=
func (h *handler) List(c *gin.Context) {
	p := query.NewParser(c.Request.URL.Query())
	f := entity.CategoryFilter{Search: p.Search(), Sort: p.Sort(sortFields), Page: p.Page()}
	if err := p.Err(); err != nil {
		api.Error(c, err)
		return
	}

	items, total, err := h.uc.List(c.Request.Context(), f)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "categories retrieved", commondto.ListData[dto.CategoryResponse]{
		Items:      dto.NewCategoryResponses(items),
		Pagination: commondto.NewPagination(total, f.Page.Page, f.Page.Limit),
	})
}

// Get GET /api/master/v1/categories/:id
func (h *handler) Get(c *gin.Context) {
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return
	}
	cat, err := h.uc.Get(c.Request.Context(), id)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "category retrieved", dto.NewCategoryResponse(cat))
}

// Create POST /api/master/v1/categories
func (h *handler) Create(c *gin.Context) {
	var req dto.CategoryRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	cat, err := h.uc.Create(c.Request.Context(), req.ToInput())
	if err != nil {
		api.Error(c, err)
		return
	}
	api.Created(c, "category created", dto.NewCategoryResponse(cat))
}

// Update PUT /api/master/v1/categories/:id
func (h *handler) Update(c *gin.Context) {
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return
	}
	var req dto.CategoryRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	cat, err := h.uc.Update(c.Request.Context(), id, req.ToInput())
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "category updated", dto.NewCategoryResponse(cat))
}

// Delete DELETE /api/master/v1/categories/:id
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
	api.OK(c, "category deleted", nil)
}
