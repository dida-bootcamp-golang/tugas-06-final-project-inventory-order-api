package handler

import (
	"time"

	"github.com/gin-gonic/gin"

	"inventory-order-api/app/features/order/dto"
	"inventory-order-api/app/features/order/usecase"
	"inventory-order-api/app/middleware"
	"inventory-order-api/common/apperror"
	commondto "inventory-order-api/common/dto"
	"inventory-order-api/common/handler/api"
	"inventory-order-api/common/query"
	"inventory-order-api/common/validator"
	"inventory-order-api/internal/entity"
)

type Handler interface {
	Create(c *gin.Context)
	List(c *gin.Context)
	Get(c *gin.Context)
	Complete(c *gin.Context)
	Cancel(c *gin.Context)
}

type handler struct{ uc usecase.Usecase }

func New(uc usecase.Usecase) Handler { return &handler{uc: uc} }

var wib = time.FixedZone("WIB", 7*60*60)

var sortFields = query.SortSpec{
	Allowed:      map[string]string{"ordered_at": "o.ordered_at", "total_amount": "o.total_amount"},
	DefaultField: "ordered_at",
	DefaultDesc:  true,
}

func actor(c *gin.Context) (int64, bool) {
	p, ok := middleware.CurrentPrincipal(c)
	if !ok {
		api.Error(c, apperror.Unauthorized("authentication required"))
		return 0, false
	}
	return p.UserID, true
}

// Create POST /api/sales/v1/orders
func (h *handler) Create(c *gin.Context) {
	userID, ok := actor(c)
	if !ok {
		return
	}
	var req dto.CreateOrderRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	o, err := h.uc.Create(c.Request.Context(), req.ToNewOrder(userID))
	if err != nil {
		api.Error(c, err)
		return
	}
	api.Created(c, "order created", dto.NewOrderDetail(o))
}

// List GET /api/sales/v1/orders?search=&status=&customer_id=&date_from=&date_to=&sort_by=&sort_order=&page=&limit=
func (h *handler) List(c *gin.Context) {
	p := query.NewParser(c.Request.URL.Query())
	f := entity.OrderFilter{
		Search:     p.Search(),
		Status:     p.OptionalEnum("status", entity.OrderStatuses...),
		CustomerID: p.OptionalID("customer_id"),
		From:       p.OptionalDate("date_from", wib),
		To:         p.OptionalDate("date_to", wib),
		Sort:       p.Sort(sortFields),
		Page:       p.Page(),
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
	api.OK(c, "orders retrieved", commondto.ListData[dto.OrderSummary]{
		Items:      dto.NewOrderSummaries(items),
		Pagination: commondto.NewPagination(total, f.Page.Page, f.Page.Limit),
	})
}

// Get GET /api/sales/v1/orders/:id
func (h *handler) Get(c *gin.Context) {
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return
	}
	o, err := h.uc.Get(c.Request.Context(), id)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "order retrieved", dto.NewOrderDetail(o))
}

// Complete POST /api/sales/v1/orders/:id/complete
func (h *handler) Complete(c *gin.Context) {
	userID, ok := actor(c)
	if !ok {
		return
	}
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return
	}
	o, err := h.uc.Complete(c.Request.Context(), userID, id)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "order completed", dto.NewOrderDetail(o))
}

// Cancel POST /api/sales/v1/orders/:id/cancel
func (h *handler) Cancel(c *gin.Context) {
	userID, ok := actor(c)
	if !ok {
		return
	}
	id, err := api.ParamID(c, "id")
	if err != nil {
		api.Error(c, err)
		return
	}
	var req dto.CancelOrderRequest
	if err := validator.BindJSON(c, &req); err != nil {
		api.Error(c, err)
		return
	}
	o, err := h.uc.Cancel(c.Request.Context(), userID, id, req.Reason)
	if err != nil {
		api.Error(c, err)
		return
	}
	api.OK(c, "order cancelled", dto.NewOrderDetail(o))
}
