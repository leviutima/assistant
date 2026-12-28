package httpapi

import (
	"net/http"

	"assistant/internal/events"
	"assistant/internal/identity"
	"assistant/internal/services"
)

type received struct {
	Added    int                `json:"added"`
	Repeated int                `json:"repeated"`
	Rejected []events.Rejection `json:"rejected"`
}

func (s *Server) register(w http.ResponseWriter, r *http.Request, caller identity.Caller) error {
	if r.PathValue("name") != caller.Service {
		return problem{http.StatusForbidden, "forbidden", "A service can only register itself"}
	}
	var registration services.Registration
	if err := read(w, r, &registration); err != nil {
		return err
	}
	if err := registration.Check(); err != nil {
		return invalid(err.Error())
	}
	if err := s.history.Register(r.Context(), caller.Service, registration, s.now()); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) receiveEvents(w http.ResponseWriter, r *http.Request, caller identity.Caller) error {
	var body struct {
		Events []events.Event `json:"events"`
	}
	registration, err := s.readBatch(w, r, caller, &body, func() int { return len(body.Events) })
	if err != nil {
		return err
	}
	accepted, rejected := events.CheckEvents(body.Events, *registration, s.now())
	added, err := s.history.SaveEvents(r.Context(), caller.Service, accepted, s.now())
	if err != nil {
		return err
	}
	respond(w, http.StatusOK, received{Added: added, Repeated: len(accepted) - added, Rejected: rejected})
	return nil
}

func (s *Server) receiveMeasurements(w http.ResponseWriter, r *http.Request, caller identity.Caller) error {
	var body struct {
		Measurements []events.Measurement `json:"measurements"`
	}
	registration, err := s.readBatch(w, r, caller, &body, func() int { return len(body.Measurements) })
	if err != nil {
		return err
	}
	accepted, rejected := events.CheckMeasurements(body.Measurements, *registration, s.now())
	added, err := s.history.SaveMeasurements(r.Context(), caller.Service, accepted, s.now())
	if err != nil {
		return err
	}
	respond(w, http.StatusOK, received{Added: added, Repeated: len(accepted) - added, Rejected: rejected})
	return nil
}

func (s *Server) readBatch(w http.ResponseWriter, r *http.Request, caller identity.Caller, body any, size func() int) (*services.Registration, error) {
	if err := read(w, r, body); err != nil {
		return nil, err
	}
	if size() == 0 || size() > events.MaxBatch {
		return nil, invalid("A batch must have 1 to 500 items")
	}
	registration, err := s.history.Registration(r.Context(), caller.Service)
	if err != nil {
		return nil, err
	}
	if registration == nil {
		return nil, problem{http.StatusConflict, "not_registered", "Register the service first"}
	}
	return registration, nil
}
