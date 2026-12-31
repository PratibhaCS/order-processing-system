package handler

import (
	"context"
	"errors"
	"net/http"
	"order-processing-system/internal/model"
	"order-processing-system/internal/repository"
	"order-processing-system/internal/service"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type orderService interface {
	Create(context.Context, service.CreateOrderInput) (*model.Order, error)
	Get(context.Context, uuid.UUID) (*model.Order, error)
	List(context.Context, *model.OrderStatus, int, int) ([]model.Order, int64, error)
	Cancel(context.Context, uuid.UUID) (*model.Order, error)
	UpdateStatus(context.Context, uuid.UUID, model.OrderStatus) (*model.Order, error)
}

type OrderHandler struct{ service orderService }

func NewOrderHandler(s *service.OrderService) *OrderHandler { return &OrderHandler{service: s} }
func (h *OrderHandler) Register(r *gin.Engine) {
	api := r.Group("/api/v1")
	api.POST("/orders", h.Create)
	api.GET("/orders", h.List)
	api.GET("/orders/:id", h.Get)
	api.PATCH("/orders/:id/status", h.UpdateStatus)
	api.PATCH("/orders/:id/cancel", h.Cancel)
}

type errorResponse struct {
	Error string `json:"error"`
}

type updateStatusRequest struct {
	Status model.OrderStatus `json:"status"`
}

func fail(c *gin.Context, code int, msg string) { c.JSON(code, errorResponse{Error: msg}) }
func parseID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid order id")
		return uuid.Nil, false
	}
	return id, true
}
// Create godoc
// @Summary      Create an order
// @Tags         orders
// @Accept       json
// @Produce      json
// @Param        order  body      service.CreateOrderInput  true  "Order payload"
// @Success      201    {object}  model.Order
// @Failure      400    {object}  errorResponse
// @Router       /api/v1/orders [post]
func (h *OrderHandler) Create(c *gin.Context) {
	var in service.CreateOrderInput
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	o, err := h.service.Create(c.Request.Context(), in)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusCreated, o)
}
// Get godoc
// @Summary      Get an order by ID
// @Tags         orders
// @Produce      json
// @Param        id   path      string  true  "Order UUID"
// @Success      200  {object}  model.Order
// @Failure      400  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Router       /api/v1/orders/{id} [get]
func (h *OrderHandler) Get(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	o, err := h.service.Get(c.Request.Context(), id)
	if err != nil {
		mapError(c, err)
		return
	}
	c.JSON(http.StatusOK, o)
}
// List godoc
// @Summary      List orders
// @Tags         orders
// @Produce      json
// @Param        status  query     string  false  "Filter by status (PENDING, PROCESSING, SHIPPED, DELIVERED, CANCELLED)"
// @Param        limit   query     int     false  "Page size (default 20, max 100)"
// @Param        offset  query     int     false  "Number of records to skip"
// @Success      200     {object}  map[string]interface{}
// @Failure      400     {object}  errorResponse
// @Router       /api/v1/orders [get]
func (h *OrderHandler) List(c *gin.Context) {
	var status *model.OrderStatus
	if raw := strings.TrimSpace(c.Query("status")); raw != "" {
		v := model.OrderStatus(strings.ToUpper(raw))
		if !v.Valid() {
			fail(c, http.StatusBadRequest, "unsupported status filter")
			return
		}
		status = &v
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	orders, total, err := h.service.List(c.Request.Context(), status, limit, offset)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not list orders")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": orders, "total": total, "limit": limit, "offset": offset})
}
// Cancel godoc
// @Summary      Cancel an order
// @Tags         orders
// @Produce      json
// @Param        id   path      string  true  "Order UUID"
// @Success      200  {object}  model.Order
// @Failure      400  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      409  {object}  errorResponse
// @Router       /api/v1/orders/{id}/cancel [patch]
func (h *OrderHandler) Cancel(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	o, err := h.service.Cancel(c.Request.Context(), id)
	if err != nil {
		mapError(c, err)
		return
	}
	c.JSON(http.StatusOK, o)
}
// UpdateStatus godoc
// @Summary      Update order status
// @Tags         orders
// @Accept       json
// @Produce      json
// @Param        id      path      string                  true  "Order UUID"
// @Param        status  body      updateStatusRequest     true  "New status"
// @Success      200     {object}  model.Order
// @Failure      400     {object}  errorResponse
// @Failure      404     {object}  errorResponse
// @Failure      409     {object}  errorResponse
// @Router       /api/v1/orders/{id}/status [patch]
func (h *OrderHandler) UpdateStatus(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var body struct {
		Status model.OrderStatus `json:"status"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	o, err := h.service.UpdateStatus(c.Request.Context(), id, body.Status)
	if err != nil {
		mapError(c, err)
		return
	}
	c.JSON(http.StatusOK, o)
}
func mapError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		fail(c, http.StatusNotFound, "order not found")
	case strings.Contains(err.Error(), "only PENDING"), strings.Contains(err.Error(), "invalid status transition"), strings.Contains(err.Error(), "unsupported target status"):
		fail(c, http.StatusConflict, err.Error())
	default:
		fail(c, http.StatusInternalServerError, "internal server error")
	}
}
