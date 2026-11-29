package school

import (
	"fmt"
	"strings"
	"testing"
)

func TestTeacherRBACAnd500StudentCSVImport(t *testing.T) {
	svc := NewService()

	// Teacher-1 sees only assigned classes (cls-3a, cls-6b), NOT cls-other
	classes := svc.ListClasses("teacher-1", "TEACHER")
	if len(classes) != 2 {
		t.Fatalf("expected 2 classes for teacher-1, got %d", len(classes))
	}
	if _, err := svc.GetClassHeatmap("teacher-1", "TEACHER", "cls-other"); err != ErrForbiddenClass {
		t.Fatalf("expected ErrForbiddenClass for unassigned class, got %v", err)
	}

	// Build 500 valid rows + 2 invalid rows
	var sb strings.Builder
	sb.WriteString("display_name,grade\n")
	for i := 1; i <= 500; i++ {
		sb.WriteString(fmt.Sprintf("Student%d Space,3\n", i))
	}
	sb.WriteString("X,3\n")      // invalid short name
	sb.WriteString("TooOld,9\n") // invalid grade (>6)

	rep, err := svc.ImportCSV("teacher-1", "TEACHER", "cls-3a", sb.String())
	if err != nil {
		t.Fatalf("ImportCSV failed: %v", err)
	}
	if rep.ImportedCount != 500 || rep.SkippedCount != 2 || len(rep.Issues) != 2 {
		t.Fatalf("unexpected CSV report: imported=%d skipped=%d issues=%d", rep.ImportedCount, rep.SkippedCount, len(rep.Issues))
	}
}

func TestImportCSVReportsPhysicalStartLines(t *testing.T) {
	svc := NewService()
	report, err := svc.ImportCSV("teacher-1", "TEACHER", "cls-3a", "\ndisplay_name,grade\n\n  \"Long\nName\",3\nX,3\nInvalid,9\n")
	if err != nil {
		t.Fatal(err)
	}
	if report.ImportedCount != 1 || len(report.Issues) != 2 || report.Issues[0].Row != 6 || report.Issues[1].Row != 7 {
		t.Fatalf("unexpected physical line numbers: %+v", report)
	}
}

func TestImportCSVPreservesUnicodeInitials(t *testing.T) {
	svc := NewService()
	report, err := svc.ImportCSV("teacher-1", "TEACHER", "cls-3a", "display_name,grade\nAlya élan,3\nBudi 李,3\nCitra putri,3\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Alya É.", "Budi 李.", "Citra P."}
	if len(report.CreatedPilots) != len(want) {
		t.Fatalf("expected %d pilots, got %d", len(want), len(report.CreatedPilots))
	}
	for i, expected := range want {
		if got := report.CreatedPilots[i].MaskedName; got != expected {
			t.Errorf("pilot %d masked name = %q, want %q", i, got, expected)
		}
	}
}

func TestAnnualPromotionRolloverIsIdempotent(t *testing.T) {
	svc := NewService()

	r1 := svc.RunAnnualPromotion(2027)
	if r1.AlreadyRan || r1.PromotedCount != 3 || r1.AlumniCount != 2 {
		t.Fatalf("unexpected first rollover result: %+v", r1)
	}
	// Re-running same academic year MUST be idempotent
	r2 := svc.RunAnnualPromotion(2027)
	if !r2.AlreadyRan {
		t.Fatalf("expected second rollover for 2027 to report AlreadyRan=true, got %+v", r2)
	}
}
