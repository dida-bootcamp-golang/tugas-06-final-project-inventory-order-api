package handler

import (
	"time"

	"github.com/gin-gonic/gin"

	"inventory-order-api/app/features/inventory/dto"
	"inventory-order-api/app/features/inventory/usecase"
	"inventory-order-api/app/middleware"
	"inventory-order-api/common/apperror"
	commondto "inventory-order-api/common/dto"
	"inventory-order-api/common/handler/api"
	"inventory-order-api/common/query"
	"inventory-order-api/common/validator"
	"inventory-order-api/internal/entity"
)

type Handler interface {
	StockIn(c *gin.Context)
	StockOut(c *gin.Context)
	Adjust(c *gin.Context)
	List(c *gin.Context)
	ListForProduct(c *gin.Context)
}

type handler struct{ uc usecase.Usecase }

func New(uc usecase.Usecase) Handler { return &handler{uc: uc} }

// wib: plain dates in filters (date_from=2026-12-01) are Indonesian business days (UTC+7).
var wib = time.FixedZone("WIB", 7*60*60)

var sortFields = query.SortSpec{
	Allowed:      map[string]string{"created_at": "m.created_at"},
	DefaultField: "created_at",
	DefaultDesc:  true,
}

// actorAndProduct returns the authenticated user (never taken from the body) and the :id path param.
func actorAndProduct(c *gin.Context) (int64, int64, bool) {
	p, ok := middleware.CurrentPrincipal(c)
	if !ok {
		api.Error(c, apperror.Unauthorized("authentication required"))
		return 0, 0, false
	}
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return 0, 0, false
	}
	return p.UserID, id, true
}

func reply(c *gin.Context, mv entity.StockMovement, err error) {
	if err != nil {
		api.Error(c, err)
		return
	}
	api.Created(c, "stock movement recorded", dto.NewMovementResponse(mv))
}

// StockIn POST /api/inventory/v1/products/:id/stock-in
func (h *handler) StockIn(c *gin.Context) {
	actor, productID, ok := actorAndProduct(c)
	if !ok {
		return
	}
	var req dto.StockInRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	mv, err := h.uc.StockIn(c.Request.Context(), actor, productID, req.Quantity, req.Reason)
	reply(c, mv, err)
}

// StockOut POST /api/inventory/v1/products/:id/stock-out
func (h *handler) StockOut(c *gin.Context) {
	actor, productID, ok := actorAndProduct(c)
	if !ok {
		return
	}
	var req dto.StockOutRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	mv, err := h.uc.StockOut(c.Request.Context(), actor, productID, req.Quantity, req.Reason)
	reply(c, mv, err)
}

// Adjust POST /api/inventory/v1/products/:id/adjustments
func (h *handler) Adjust(c *gin.Context) {
	actor, productID, ok := actorAndProduct(c)
	if !ok {
		return
	}
	var req dto.AdjustmentRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	mv, err := h.uc.Adjust(c.Request.Context(), actor, productID, *req.CountedStock, req.Reason)
	reply(c, mv, err)
}

// List GET /api/inventory/v1/stock-movements?product_id=&type=&date_from=&date_to=&sort_by=&sort_order=&page=&limit=
func (h *handler) List(c *gin.Context) {
	p := query.NewParser(c.Request.URL.Query())
	h.list(c, p, p.OptionalID("product_id"))
}

// ListForProduct GET /api/inventory/v1/products/:id/stock-movements
func (h *handler) ListForProduct(c *gin.Context) {
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return
	}
	h.list(c, query.NewParser(c.Request.URL.Query()), &id)
}

func (h *handler) list(c *gin.Context, p *query.Parser, productID *int64) {
	f := entity.StockMovementFilter{
		ProductID: productID,
		Type:      p.OptionalEnum("type", entity.MovementTypes...),
		From:      p.OptionalDate("date_from", wib),
		To:        p.OptionalDate("date_to", wib),
		Sort:      p.Sort(sortFields),
		Page:      p.Page(),
	}
	if f.To != nil && len(c.Query("date_to")) == len(time.DateOnly) {
		end := f.To.AddDate(0, 0, 1) // a plain date_to includes that whole day
		f.To = &end
	}
	if f.From != nil && f.To != nil && !f.From.Before(*f.To) {
		p.Conflict("date_from", "must be before date_to")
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
	api.OK(c, "stock movements retrieved", commondto.ListData[dto.MovementResponse]{
		Items:      dto.NewMovementResponses(items),
		Pagination: commondto.NewPagination(total, f.Page.Page, f.Page.Limit),
	})
}
