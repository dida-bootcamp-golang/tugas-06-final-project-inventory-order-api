package handler

import (
	"github.com/gin-gonic/gin"

	"inventory-order-api/app/features/customer/dto"
	"inventory-order-api/app/features/customer/usecase"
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

var sortFields = query.SortSpec{
	Allowed:      map[string]string{"name": "name", "created_at": "created_at"},
	DefaultField: "created_at",
	DefaultDesc:  true,
}

// List GET /api/master/v1/customers?search=&is_active=&sort_by=&sort_order=&page=&limit=
func (h *handler) List(c *gin.Context) {
	p := query.NewParser(c.Request.URL.Query())
	f := entity.CustomerFilter{
		Search:   p.Search(),
		IsActive: p.OptionalBool("is_active"),
		Sort:     p.Sort(sortFields),
		Page:     p.Page(),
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
	api.OK(c, "customers retrieved", commondto.ListData[dto.CustomerResponse]{
		Items:      dto.NewCustomerResponses(items),
		Pagination: commondto.NewPagination(total, f.Page.Page, f.Page.Limit),
	})
}

// Get GET /api/master/v1/customers/:id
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
	api.OK(c, "customer retrieved", dto.NewCustomerResponse(p))
}

// Create POST /api/master/v1/customers
func (h *handler) Create(c *gin.Context) {
	var req dto.CustomerRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	p, err := h.uc.Create(c.Request.Context(), req.ToWrite())
	if err != nil {
		api.Error(c, err)
		return
	}
	api.Created(c, "customer created", dto.NewCustomerResponse(p))
}

// Update PUT /api/master/v1/customers/:id (is_active omitted = unchanged, email "" = remove)
func (h *handler) Update(c *gin.Context) {
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return
	}
	var req dto.CustomerRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	p, err := h.uc.Update(c.Request.Context(), id, req.ToWrite())
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "customer updated", dto.NewCustomerResponse(p))
}

// Delete DELETE /api/master/v1/customers/:id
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
	api.OK(c, "customer deleted", nil)
}
