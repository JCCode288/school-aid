package db

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"schoolaid/internal/contract"
)

// Constraint names that mean something a person can act on.
var constraintCodes = map[string]string{
	"one_nik_per_period_idx":                    "nik_used_in_period",
	"one_open_application_idx":                  "second_open_application",
	"application_period_id_student_id_key":      "already_applied_in_period",
	"one_open_request_idx":                      "request_already_open",
	"one_live_override_idx":                     "override_already_open",
	"student_school_id_nik_hmac_key":            "nik_on_two_students",
	"student_school_id_student_no_key":          "student_no_used",
	"user_account_school_id_login_key":          "login_used",
	"school_npsn_key":                           "school_already_registered",
	"school_slug_key":                           "school_address_used",
	"aid_period_school_id_name_key":             "period_name_used",
	"survey_application_id_round_key":           "visit_already_assigned",
	"survey_school_id_application_id_round_key": "visit_already_assigned",
	"excel_is_checked":                          "visit_not_checked",
	"user_role_school_id_role_fkey":             "role_unknown",
	"home_location_point_check":                 "position_outside_indonesia",
}

// Messages raised by the schema's triggers, matched by their start. Each is covered by a store test.
var raiseCodes = []struct{ prefix, code string }{
	{"evidence is missing", "evidence_missing"},
	{"missing home position", "home_position_missing"},
	{"missing consent", "consent_missing"},
	{"not approved by the workflow", "not_approved_yet"},
	{"this aid period needs a home visit", "visit_required"},
	{"this application is already decided", "already_decided"},
	{"this visit is already recorded", "visit_already_recorded"},
	{"survey answers missing or not allowed", "survey_answers_invalid"},
	{"unknown survey questions", "survey_question_unknown"},
	{"already sent: captions", "album_locked"},
	{"proposers cannot approve their own", "own_proposal"},
	{"this user is not an approver", "not_an_approver"},
	{"this request is already closed", "request_closed"},
	{"only the proposer can cancel", "only_proposer_cancels"},
	{"no active workflow", "no_workflow"},
	{"this workflow has been used", "workflow_used"},
	{"decisions have started", "period_fixed"},
	{"an account cannot be both applicant and staff", "accounts_apart"},
	{"criterion weights must add up to 100", "weights_not_100"},
	{"an active rubric is frozen", "rubric_frozen"},
	{"no decision recorded for this result", "no_decision"},
	{"an override cannot be rewritten", "override_frozen"},
	{"setup code is wrong or has expired", "setup_code_wrong"},
	{"this server already has its school", "school_already_registered"},
}

// Problem turns a database refusal into a code; other errors pass through unchanged.
func Problem(err error) error {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return err
	}
	if code, ok := constraintCodes[pg.ConstraintName]; ok {
		return &contract.Problem{Status: http.StatusConflict, Code: code}
	}
	switch pg.Code {
	case "P0001":
		for _, r := range raiseCodes {
			if strings.HasPrefix(pg.Message, r.prefix) {
				return &contract.Problem{Status: http.StatusConflict, Code: r.code}
			}
		}
	case "23514":
		return &contract.Problem{Status: http.StatusUnprocessableEntity, Code: "value_not_allowed", Field: pg.ConstraintName}
	case "23505":
		return &contract.Problem{Status: http.StatusConflict, Code: "already_exists"}
	case "23503":
		return &contract.Problem{Status: http.StatusUnprocessableEntity, Code: "reference_unknown"}
	case "40001":
		return &contract.Problem{Status: http.StatusConflict, Code: "try_again"}
	}
	return err
}
