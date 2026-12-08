package services

import (
	"context"

	"github.com/agopalakrishnan/teams360/backend/domain/healthcheck"
	"github.com/agopalakrishnan/teams360/backend/domain/organization"
	"github.com/agopalakrishnan/teams360/backend/domain/team"
	"github.com/agopalakrishnan/teams360/backend/domain/user"
	"github.com/agopalakrishnan/teams360/backend/infrastructure/email"
	"github.com/agopalakrishnan/teams360/backend/pkg/logger"
)

// NotificationService orchestrates email notifications for survey submissions.
type NotificationService struct {
	sender   email.Sender // nil when email is not configured
	teamRepo team.Repository
	userRepo user.Repository
	orgRepo  organization.Repository
}

// NewNotificationService creates a new notification service.
// sender may be nil (email disabled).
func NewNotificationService(
	sender email.Sender,
	teamRepo team.Repository,
	userRepo user.Repository,
	orgRepo organization.Repository,
) *NotificationService {
	return &NotificationService{
		sender:   sender,
		teamRepo: teamRepo,
		userRepo: userRepo,
		orgRepo:  orgRepo,
	}
}

// SendIndividualSurveyEmail sends a copy of the survey responses to the user's email.
// Errors are logged but never returned (fire-and-forget).
func (n *NotificationService) SendIndividualSurveyEmail(ctx context.Context, session *healthcheck.HealthCheckSession) {
	log := logger.Get()

	if n.sender == nil {
		log.Debug("email not configured, skipping individual survey email")
		return
	}

	// Look up user
	usr, err := n.userRepo.FindByID(ctx, session.UserID)
	if err != nil {
		log.WithField("user_id", session.UserID).Warn("notification: failed to find user for individual email")
		return
	}

	if usr.Email == "" {
		log.WithField("user_id", session.UserID).Debug("notification: user has no email, skipping")
		return
	}

	// Look up team name
	tm, err := n.teamRepo.FindByID(ctx, session.TeamID)
	if err != nil {
		log.WithField("team_id", session.TeamID).Warn("notification: failed to find team for individual email")
		return
	}

	// Build dimension results with names
	dimensions := n.buildDimensionResults(ctx, session.Responses)

	data := email.IndividualSurveyEmailData{
		UserName:         usr.Name,
		TeamName:         tm.Name,
		AssessmentPeriod: session.AssessmentPeriod,
		SurveyType:       session.SurveyType,
		Dimensions:       dimensions,
	}

	htmlBody := email.RenderIndividualSurveyEmail(data)
	subject := "Teams360 — Your Health Check Submission (" + tm.Name + ")"

	if err := n.sender.SendHTML(ctx, usr.Email, subject, htmlBody); err != nil {
		log.WithError(err).WithField("to", usr.Email).Warn("notification: failed to send individual survey email")
	} else {
		log.WithField("to", usr.Email).Info("notification: individual survey email sent")
	}
}

// SendPostWorkshopEmails sends the submitter an individual copy of their
// post-workshop survey. No summary is sent to the team's distribution list.
func (n *NotificationService) SendPostWorkshopEmails(ctx context.Context, session *healthcheck.HealthCheckSession) {
	n.SendIndividualSurveyEmail(ctx, session)
}

// SendPostWorkshopCompletedToSupervisor tells the person the submitter (the team
// lead) reports to that the pod's post-workshop survey is completed, with a link
// to log in. It sends nothing when the submitter reports to nobody or the
// supervisor has no email. Errors are logged but never returned (fire-and-forget).
func (n *NotificationService) SendPostWorkshopCompletedToSupervisor(ctx context.Context, session *healthcheck.HealthCheckSession) {
	log := logger.Get()

	if n.sender == nil {
		log.Debug("email not configured, skipping post-workshop supervisor email")
		return
	}

	submitter, err := n.userRepo.FindByID(ctx, session.UserID)
	if err != nil || submitter == nil {
		log.WithField("user_id", session.UserID).Warn("notification: failed to find submitter for supervisor email")
		return
	}
	if submitter.ReportsTo == nil || *submitter.ReportsTo == "" || *submitter.ReportsTo == submitter.ID {
		log.WithField("user_id", submitter.ID).Debug("notification: submitter reports to no one, skipping supervisor email")
		return
	}

	supervisor, err := n.userRepo.FindByID(ctx, *submitter.ReportsTo)
	if err != nil || supervisor == nil {
		log.WithField("supervisor_id", *submitter.ReportsTo).Warn("notification: failed to find supervisor for post-workshop email")
		return
	}
	if supervisor.Email == "" {
		log.WithField("supervisor_id", supervisor.ID).Debug("notification: supervisor has no email, skipping")
		return
	}

	tm, err := n.teamRepo.FindByID(ctx, session.TeamID)
	if err != nil || tm == nil {
		log.WithField("team_id", session.TeamID).Warn("notification: failed to find team for supervisor email")
		return
	}

	htmlBody := email.RenderPostWorkshopCompletedEmail(email.PostWorkshopCompletedEmailData{
		RecipientName:    supervisor.Name,
		TeamName:         tm.Name,
		AssessmentPeriod: session.AssessmentPeriod,
		SubmittedBy:      submitter.Name,
		LoginURL:         email.AppLoginURL(),
	})

	if err := n.sender.SendHTML(ctx, supervisor.Email, email.PostWorkshopCompletedSubject(tm.Name), htmlBody); err != nil {
		log.WithError(err).WithField("to", supervisor.Email).Warn("notification: failed to send post-workshop supervisor email")
	} else {
		log.WithField("to", supervisor.Email).Info("notification: post-workshop supervisor email sent")
	}
}

// buildDimensionResults maps session responses to DimensionResult with resolved names.
func (n *NotificationService) buildDimensionResults(ctx context.Context, responses []healthcheck.HealthCheckResponse) []email.DimensionResult {
	// Load dimension names
	dimMap := make(map[string]string)
	if dims, err := n.orgRepo.FindDimensions(ctx); err == nil {
		for _, d := range dims {
			dimMap[d.ID] = d.Name
		}
	}

	results := make([]email.DimensionResult, len(responses))
	for i, r := range responses {
		name := r.DimensionID
		if n, ok := dimMap[r.DimensionID]; ok {
			name = n
		}
		results[i] = email.DimensionResult{
			Name:    name,
			Score:   r.Score,
			Trend:   r.Trend,
			Comment: r.Comment,
		}
	}
	return results
}
