package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/datdev2409/lab-admin-go/internal/auth"
	"github.com/datdev2409/lab-admin-go/internal/models"
	"github.com/datdev2409/lab-admin-go/internal/storage"
	"go.uber.org/zap"
)

func TestPatientRoutePassesIDToStorage(t *testing.T) {
	t.Setenv("JWT_SECRET", t.Name())
	token, err := auth.GenerateJWT("test-user")
	if err != nil {
		t.Fatal(err)
	}

	const patientID = "patient_test"
	store := &patientRouteStorage{}
	router := NewHandler(store, zap.NewNop()).Router
	req := httptest.NewRequest(http.MethodGet, "/api/v1/patients/"+patientID, nil)
	req.AddCookie(&http.Cookie{Name: "auth_token", Value: token})
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("response status = %d, want %d. Body: %s", res.Code, http.StatusOK, res.Body)
	}
	if store.gotID != patientID || !strings.Contains(res.Body.String(), patientID) {
		t.Fatalf("storage got ID %q, want %q. Body: %s", store.gotID, patientID, res.Body)
	}
}

type patientRouteStorage struct {
	storage.Storage
	gotID string
}

func (s *patientRouteStorage) GetPatientById(_ context.Context, id string) (*models.Patient, error) {
	s.gotID = id
	return &models.Patient{ID: id}, nil
}
