package email

import (
	"strings"
	"testing"
)

func TestAppLoginURL(t *testing.T) {
	t.Setenv("APP_BASE_URL", "")
	if got, want := AppLoginURL(), "https://teams360.int.ccs.guidewire.net/login"; got != want {
		t.Fatalf("default login URL = %q, want %q", got, want)
	}

	t.Setenv("APP_BASE_URL", " https://teams360.example.com/ ")
	if got, want := AppLoginURL(), "https://teams360.example.com/login"; got != want {
		t.Fatalf("overridden login URL = %q, want %q", got, want)
	}
}

func TestRenderPostWorkshopCompletedEmail(t *testing.T) {
	body := RenderPostWorkshopCompletedEmail(PostWorkshopCompletedEmailData{
		RecipientName:    "Dana Director",
		TeamName:         "Kabini <Dev>",
		AssessmentPeriod: "2026 - 1st Half",
		SubmittedBy:      "Lee Lead",
		LoginURL:         "https://teams360.int.ccs.guidewire.net/login",
	})

	for _, want := range []string{
		"Hi Dana Director,",
		"post-workshop survey for pod - <strong>Kabini &lt;Dev&gt;</strong> is completed",
		"2026 - 1st Half",
		"Submitted by: Lee Lead",
		`href="https://teams360.int.ccs.guidewire.net/login"`,
		"Click here to view details",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("email body missing %q", want)
		}
	}
	if strings.Contains(body, "Kabini <Dev>") {
		t.Error("pod name was not HTML-escaped")
	}
}

func TestPostWorkshopCompletedSubject(t *testing.T) {
	if got, want := PostWorkshopCompletedSubject("Kabini"), "Teams360 — Post-Workshop Survey Completed (Kabini)"; got != want {
		t.Fatalf("subject = %q, want %q", got, want)
	}
}
