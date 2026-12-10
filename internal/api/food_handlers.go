package api

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/trezutil/trezutil/internal/application/food"
	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/packages/auth"
)

// FoodHandler serves /api/v1/food/*: what customers browse, the restaurant's console and the administrator's
// validation. Authorization lives in the food service; anonymous callers reach only "nearby" and a restaurant page.
type FoodHandler struct{ svc *food.Service }

// NewFoodHandler creates the handler.
func NewFoodHandler(svc *food.Service) *FoodHandler { return &FoodHandler{svc: svc} }

// Register adds the routes.
func (h *FoodHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/food/nearby", h.nearby)
	mux.HandleFunc("GET /api/v1/food/restaurants/{store_id}", h.menu)
	mux.HandleFunc("GET /api/v1/food/mine", h.mine)
	mux.HandleFunc("GET /api/v1/food/restaurants/{store_id}/manage", h.manage)
	mux.HandleFunc("PUT /api/v1/food/restaurants/{store_id}", h.saveProfile)
	mux.HandleFunc("PUT /api/v1/food/restaurants/{store_id}/hours", h.setHours)
	mux.HandleFunc("PUT /api/v1/food/restaurants/{store_id}/closures", h.setClosures)
	mux.HandleFunc("POST /api/v1/food/restaurants/{store_id}/accepting", h.setAccepting)
	mux.HandleFunc("POST /api/v1/food/restaurants/{store_id}/submit", h.submit)
	mux.HandleFunc("POST /api/v1/food/restaurants/{store_id}/sections", h.saveSection)
	mux.HandleFunc("DELETE /api/v1/food/restaurants/{store_id}/sections/{section_id}", h.deleteSection)
	mux.HandleFunc("PUT /api/v1/food/restaurants/{store_id}/dishes/{listing_id}", h.saveDish)
	mux.HandleFunc("POST /api/v1/food/restaurants/{store_id}/dishes/{listing_id}/available", h.dishAvailable)
	mux.HandleFunc("GET /api/v1/food/admin/pending", h.pending)
	mux.HandleFunc("POST /api/v1/food/admin/restaurants/{store_id}/{decision}", h.decide)
}

func (h *FoodHandler) fail(w http.ResponseWriter, err error) {
	reply := func(status int, code, message string) {
		writeJSON(w, ErrorResponse{Error: Error{Code: code, Message: message}}, status)
	}
	switch {
	case errors.Is(err, domain.ErrInsufficientPermissions):
		reply(http.StatusForbidden, "FORBIDDEN", "Insufficient permissions")
	case errors.Is(err, domain.ErrRestaurantNotFound):
		reply(http.StatusNotFound, "RESTAURANT_NOT_FOUND", "Restaurant not found")
	case errors.Is(err, domain.ErrDishNotFound):
		reply(http.StatusNotFound, "DISH_NOT_FOUND", "Dish not found")
	case errors.Is(err, food.ErrNotReady):
		reply(http.StatusConflict, "RESTAURANT_NOT_READY", err.Error())
	case errors.Is(err, domain.ErrInvalidRestaurant), errors.Is(err, domain.ErrInvalidOptions), errors.Is(err, domain.ErrInvalidOpeningWindow):
		reply(http.StatusBadRequest, "INVALID_REQUEST", err.Error())
	default:
		writeFailure(w, "FOOD_FAILED", err)
	}
}

func restaurantJSON(r domain.Restaurant) map[string]interface{} {
	out := map[string]interface{}{
		"store_id": r.StoreID, "name": r.Name, "description": r.Description, "address": r.Address,
		"cuisines": r.Cuisines, "prep_minutes": r.PrepMinutes, "min_order_minor": r.MinOrderMinor, "currency": r.Currency,
		"pickup_allowed": r.PickupAllowed, "rating": r.Rating(), "rating_count": r.RatingCount,
	}
	if r.HasLocation() {
		out["latitude"], out["longitude"] = *r.Latitude, *r.Longitude
	}
	return out
}

// ownerJSON adds what only the restaurant and the administrators may see.
func ownerJSON(r domain.Restaurant) map[string]interface{} {
	out := restaurantJSON(r)
	out["organization_id"], out["status"], out["accepting"], out["review_note"] = r.OrganizationID, r.Status, r.Accepting, r.ReviewNote
	return out
}

func cardJSON(c food.Card, withDistance bool) map[string]interface{} {
	out := restaurantJSON(c.Restaurant)
	out["open"] = c.State == domain.OrderableNow
	out["state"] = c.State
	if c.NextOpening != nil {
		out["next_opening"] = c.NextOpening.Format(time.RFC3339)
	}
	if withDistance {
		out["distance_km"] = math.Round(c.Km*10) / 10
	}
	return out
}

// nearby handles GET /api/v1/food/nearby?lat=&lng=&radius_km=&cuisine=&open=1&limit=. The position is used to search
// and is not stored.
func (h *FoodHandler) nearby(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lat, errLat := strconv.ParseFloat(q.Get("lat"), 64)
	lng, errLng := strconv.ParseFloat(q.Get("lng"), 64)
	if errLat != nil || errLng != nil {
		writeJSON(w, ErrorResponse{Error: Error{Code: "POSITION_REQUIRED", Message: "lat and lng are required"}}, http.StatusBadRequest)
		return
	}
	radius, _ := strconv.ParseFloat(q.Get("radius_km"), 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	cards, err := h.svc.Nearby(r.Context(), domain.NearbyQuery{Latitude: lat, Longitude: lng, RadiusKm: radius,
		Cuisine: q.Get("cuisine"), OpenOnly: q.Get("open") == "1" || q.Get("open") == "true", Limit: limit})
	if err != nil {
		h.fail(w, err)
		return
	}
	items := make([]map[string]interface{}, 0, len(cards))
	for _, c := range cards {
		items = append(items, cardJSON(c, true))
	}
	writeJSON(w, map[string]interface{}{"restaurants": items}, http.StatusOK)
}

func windowsJSON(ws []domain.OpeningWindow) []map[string]int {
	out := make([]map[string]int, 0, len(ws))
	for _, w := range ws {
		out = append(out, map[string]int{"weekday": int(w.Weekday), "open": w.Open, "close": w.Close})
	}
	return out
}

func (h *FoodHandler) menu(w http.ResponseWriter, r *http.Request) {
	m, err := h.svc.Menu(r.Context(), r.PathValue("store_id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, map[string]interface{}{"restaurant": cardJSON(m.Card, false), "hours": windowsJSON(m.Hours),
		"sections": sectionsJSON(m.Sections), "dishes": dishesJSON(m.Dishes)}, http.StatusOK)
}

// manage handles GET /api/v1/food/restaurants/{store_id}/manage: the owner's view, drafts included.
func (h *FoodHandler) manage(w http.ResponseWriter, r *http.Request) {
	userID, ok := foodCaller(w, r, nil)
	if !ok {
		return
	}
	m, err := h.svc.Manage(r.Context(), userID, r.PathValue("store_id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, map[string]interface{}{"restaurant": ownerJSON(m.Restaurant), "hours": windowsJSON(m.Hours), "closures": m.Closures,
		"sections": sectionsJSON(m.Sections), "dishes": dishesJSON(m.Dishes)}, http.StatusOK)
}

func sectionsJSON(list []domain.MenuSection) []map[string]interface{} {
	sections := make([]map[string]interface{}, 0, len(list))
	for _, s := range list {
		sections = append(sections, map[string]interface{}{"id": s.ID, "name": s.Name, "sort": s.Sort})
	}
	return sections
}

func dishesJSON(list []domain.Dish) []map[string]interface{} {
	dishes := make([]map[string]interface{}, 0, len(list))
	for _, d := range list {
		groups := make([]map[string]interface{}, 0, len(d.Groups))
		for _, g := range d.Groups {
			options := make([]map[string]interface{}, 0, len(g.Options))
			for _, o := range g.Options {
				options = append(options, map[string]interface{}{"id": o.ID, "name": o.Name, "price_delta_minor": o.PriceDeltaMinor, "available": o.Available})
			}
			groups = append(groups, map[string]interface{}{"id": g.ID, "name": g.Name, "min": g.Min, "max": g.Max, "options": options})
		}
		dishes = append(dishes, map[string]interface{}{"listing_id": d.ListingID, "section_id": d.SectionID, "title": d.Title,
			"description": d.Description, "image_url": d.ImageURL, "price_minor": d.PriceMinor, "currency": d.Currency,
			"sold_out": !d.Available, "published": d.Published, "prep_minutes": d.PrepMinutes, "sort": d.Sort, "allergens": d.Allergens, "option_groups": groups})
	}
	return dishes
}

func (h *FoodHandler) mine(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	list, err := h.svc.Mine(r.Context(), userID, r.URL.Query().Get("organization_id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeOwners(w, list)
}

func writeOwners(w http.ResponseWriter, list []domain.Restaurant) {
	items := make([]map[string]interface{}, 0, len(list))
	for _, x := range list {
		items = append(items, ownerJSON(x))
	}
	writeJSON(w, map[string]interface{}{"restaurants": items}, http.StatusOK)
}

// foodCaller reads the caller and the JSON body into v; it answers the error itself.
func foodCaller(w http.ResponseWriter, r *http.Request, v interface{}) (string, bool) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return "", false
	}
	if v != nil {
		if err := readJSONBody(r, v); err != nil {
			writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "Invalid request format"}}, http.StatusBadRequest)
			return "", false
		}
	}
	return userID, true
}

func (h *FoodHandler) saveProfile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OrganizationID string   `json:"organization_id"`
		Accepting      *bool    `json:"accepting"`
		Cuisines       []string `json:"cuisines"`
		PrepMinutes    int      `json:"prep_minutes"`
		MinOrderMinor  int64    `json:"min_order_minor"`
		Currency       string   `json:"currency"`
		PickupAllowed  *bool    `json:"pickup_allowed"`
		Latitude       *float64 `json:"latitude"`
		Longitude      *float64 `json:"longitude"`
	}
	userID, ok := foodCaller(w, r, &req)
	if !ok {
		return
	}
	on := func(b *bool) bool { return b == nil || *b }
	saved, err := h.svc.SaveProfile(r.Context(), userID, domain.Restaurant{StoreID: r.PathValue("store_id"), OrganizationID: req.OrganizationID,
		Accepting: on(req.Accepting), Cuisines: req.Cuisines, PrepMinutes: req.PrepMinutes, MinOrderMinor: req.MinOrderMinor,
		Currency: req.Currency, PickupAllowed: on(req.PickupAllowed), Latitude: req.Latitude, Longitude: req.Longitude})
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, ownerJSON(*saved), http.StatusOK)
}

func (h *FoodHandler) done(w http.ResponseWriter, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *FoodHandler) setHours(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Windows []struct {
			Weekday int `json:"weekday"`
			Open    int `json:"open"`
			Close   int `json:"close"`
		} `json:"windows"`
	}
	userID, ok := foodCaller(w, r, &req)
	if !ok {
		return
	}
	windows := make([]domain.OpeningWindow, 0, len(req.Windows))
	for _, x := range req.Windows {
		windows = append(windows, domain.OpeningWindow{Weekday: time.Weekday(x.Weekday), Open: x.Open, Close: x.Close})
	}
	h.done(w, h.svc.SetHours(r.Context(), userID, r.PathValue("store_id"), windows))
}

func (h *FoodHandler) setClosures(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Days []string `json:"days"`
	}
	userID, ok := foodCaller(w, r, &req)
	if !ok {
		return
	}
	h.done(w, h.svc.SetClosures(r.Context(), userID, r.PathValue("store_id"), req.Days))
}

func (h *FoodHandler) setAccepting(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Accepting bool `json:"accepting"`
	}
	userID, ok := foodCaller(w, r, &req)
	if !ok {
		return
	}
	h.done(w, h.svc.SetAccepting(r.Context(), userID, r.PathValue("store_id"), req.Accepting))
}

func (h *FoodHandler) submit(w http.ResponseWriter, r *http.Request) {
	userID, ok := foodCaller(w, r, nil)
	if !ok {
		return
	}
	h.done(w, h.svc.SubmitForReview(r.Context(), userID, r.PathValue("store_id")))
}

func (h *FoodHandler) saveSection(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Sort int    `json:"sort"`
	}
	userID, ok := foodCaller(w, r, &req)
	if !ok {
		return
	}
	saved, err := h.svc.SaveSection(r.Context(), userID, domain.MenuSection{ID: req.ID, StoreID: r.PathValue("store_id"), Name: req.Name, Sort: req.Sort})
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, map[string]interface{}{"id": saved.ID, "name": saved.Name, "sort": saved.Sort}, http.StatusOK)
}

func (h *FoodHandler) deleteSection(w http.ResponseWriter, r *http.Request) {
	userID, ok := foodCaller(w, r, nil)
	if !ok {
		return
	}
	h.done(w, h.svc.DeleteSection(r.Context(), userID, r.PathValue("store_id"), r.PathValue("section_id")))
}

func (h *FoodHandler) saveDish(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SectionID    string   `json:"section_id"`
		Available    *bool    `json:"available"`
		Allergens    []string `json:"allergens"`
		PrepMinutes  int      `json:"prep_minutes"`
		Sort         int      `json:"sort"`
		OptionGroups []struct {
			Name    string `json:"name"`
			Min     int    `json:"min"`
			Max     int    `json:"max"`
			Options []struct {
				Name            string `json:"name"`
				PriceDeltaMinor int64  `json:"price_delta_minor"`
				Available       *bool  `json:"available"`
			} `json:"options"`
		} `json:"option_groups"`
	}
	userID, ok := foodCaller(w, r, &req)
	if !ok {
		return
	}
	dish := domain.Dish{ListingID: r.PathValue("listing_id"), StoreID: r.PathValue("store_id"), SectionID: req.SectionID,
		Available: req.Available == nil || *req.Available, Allergens: domain.NormalizeCuisines(req.Allergens), PrepMinutes: req.PrepMinutes, Sort: req.Sort}
	for _, g := range req.OptionGroups {
		group := domain.OptionGroup{Name: g.Name, Min: g.Min, Max: g.Max}
		for _, o := range g.Options {
			group.Options = append(group.Options, domain.Option{Name: o.Name, PriceDeltaMinor: o.PriceDeltaMinor, Available: o.Available == nil || *o.Available})
		}
		dish.Groups = append(dish.Groups, group)
	}
	h.done(w, h.svc.SaveDish(r.Context(), userID, dish))
}

func (h *FoodHandler) dishAvailable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Available bool `json:"available"`
	}
	userID, ok := foodCaller(w, r, &req)
	if !ok {
		return
	}
	h.done(w, h.svc.SetDishAvailable(r.Context(), userID, r.PathValue("store_id"), r.PathValue("listing_id"), req.Available))
}

func (h *FoodHandler) pending(w http.ResponseWriter, r *http.Request) {
	userID, ok := foodCaller(w, r, nil)
	if !ok {
		return
	}
	list, err := h.svc.Pending(r.Context(), userID)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeOwners(w, list)
}

func (h *FoodHandler) decide(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.RequireUser(w, r)
	if !ok {
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	_ = readJSONBody(r, &req) // an approval has no body
	h.done(w, h.svc.Decide(r.Context(), userID, r.PathValue("store_id"), food.Decision(r.PathValue("decision")), req.Note))
}
