package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/dzensoul/taskservice/internal/authctx"
	"github.com/dzensoul/taskservice/internal/domain"
	"github.com/dzensoul/taskservice/internal/service"
)

type TeamEndpoints struct {
	Collection http.Handler
	Invitation http.Handler
}

type teamHandler struct{ service *service.TeamService }

type teamRequest struct {
	Name string `json:"name"`
}
type inviteRequest struct {
	Email string      `json:"email"`
	Role  domain.Role `json:"role"`
}
type teamResponse struct {
	ID        uint64      `json:"id"`
	Name      string      `json:"name"`
	CreatedBy uint64      `json:"created_by"`
	Role      domain.Role `json:"role"`
}
type invitationResponse struct {
	UserID           uint64      `json:"user_id"`
	Role             domain.Role `json:"role"`
	NotificationSent bool        `json:"notification_sent"`
}

func NewTeamEndpoints(teamService *service.TeamService) TeamEndpoints {
	h := &teamHandler{service: teamService}
	return TeamEndpoints{Collection: http.HandlerFunc(h.collection), Invitation: http.HandlerFunc(h.invite)}
}

func (h *teamHandler) collection(w http.ResponseWriter, r *http.Request) {
	userID, ok := authctx.UserID(r.Context())
	if !ok {
		WriteDomainError(w, domain.ErrUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodPost:
		var request teamRequest
		if decodeRequest(w, r, &request) != nil {
			WriteError(w, http.StatusBadRequest, "validation_error", "invalid request body")
			return
		}
		team, err := h.service.Create(r.Context(), userID, request.Name)
		if err != nil {
			WriteDomainError(w, err)
			return
		}
		WriteSuccess(w, http.StatusCreated, toTeamResponse(team))
	case http.MethodGet:
		teams, err := h.service.List(r.Context(), userID)
		if err != nil {
			WriteDomainError(w, err)
			return
		}
		response := make([]teamResponse, 0, len(teams))
		for _, team := range teams {
			response = append(response, toTeamResponse(team))
		}
		WriteSuccess(w, http.StatusOK, response)
	default:
		w.Header().Set("Allow", "GET, POST")
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	}
}

func (h *teamHandler) invite(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/teams/")
	idText, suffix, ok := strings.Cut(path, "/")
	if !ok || suffix != "invite" {
		WriteError(w, http.StatusNotFound, "not_found", "route not found")
		return
	}
	teamID, err := strconv.ParseUint(idText, 10, 64)
	if err != nil || teamID == 0 {
		WriteError(w, http.StatusNotFound, "not_found", "route not found")
		return
	}
	actorID, ok := authctx.UserID(r.Context())
	if !ok {
		WriteDomainError(w, domain.ErrUnauthorized)
		return
	}
	var request inviteRequest
	if decodeRequest(w, r, &request) != nil {
		WriteError(w, http.StatusBadRequest, "validation_error", "invalid request body")
		return
	}
	result, err := h.service.Invite(r.Context(), actorID, teamID, request.Email, request.Role)
	if err != nil {
		WriteDomainError(w, err)
		return
	}
	status := http.StatusCreated
	if !result.NotificationSent {
		status = http.StatusAccepted
	}
	WriteSuccess(w, status, invitationResponse{UserID: result.Member.UserID, Role: result.Member.Role, NotificationSent: result.NotificationSent})
}

func toTeamResponse(team domain.Team) teamResponse {
	return teamResponse{ID: team.ID, Name: team.Name, CreatedBy: team.CreatedBy, Role: team.Role}
}
