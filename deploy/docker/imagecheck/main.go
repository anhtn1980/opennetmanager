// Command imagecheck holds the checks on the reports about the container image
// (CARD-M1-45):
//
//	imagecheck grype2osv -in grype.json -out osv.json
//	imagecheck sbom -in image.spdx.json -require name,name
//
// grype2osv rewrites a Grype JSON report in the part of the osv-scanner format
// that tools/ci/vulngate reads, so the image scan gets the same threshold and
// the same exceptions file as the source scan (SPEC-004 SEC-080). sbom fails
// when an SBOM is not SPDX or lacks a package that must be in it, so an empty
// result of the generator cannot pass (SEC-083).
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
)

type grypeVuln struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	CVSS     []struct {
		Metrics struct {
			BaseScore float64 `json:"baseScore"`
		} `json:"metrics"`
	} `json:"cvss"`
}

type grypeReport struct {
	Matches *[]struct {
		Vulnerability grypeVuln   `json:"vulnerability"`
		Related       []grypeVuln `json:"relatedVulnerabilities"`
		Artifact      struct {
			Name string `json:"name"`
		} `json:"artifact"`
	} `json:"matches"`
	Distro struct {
		Name string `json:"name"`
	} `json:"distro"`
	Descriptor struct {
		Name string `json:"name"`
	} `json:"descriptor"`
}

type osvPackage struct {
	Package         osvName    `json:"package"`
	Groups          []osvGroup `json:"groups"`
	Vulnerabilities []osvVuln  `json:"vulnerabilities"`
}

type osvName struct {
	Name string `json:"name"`
}

type osvGroup struct {
	IDs         []string `json:"ids"`
	MaxSeverity string   `json:"max_severity"`
}

type osvVuln struct {
	ID       string `json:"id"`
	Database struct {
		Severity string `json:"severity"`
	} `json:"database_specific"`
}

type osvResult struct {
	Packages []osvPackage `json:"packages"`
}

type osvReport struct {
	Results []osvResult `json:"results"`
}

// severities in rising order, in the spelling vulngate knows. Grype's
// "Negligible" counts as low; "Unknown" and anything new count as unrated,
// which vulngate fails.
var severities = []string{"", "LOW", "MEDIUM", "HIGH", "CRITICAL"}

func rank(grype string) int {
	s := strings.ToUpper(grype)
	if s == "NEGLIGIBLE" {
		s = "LOW"
	}
	return max(slices.Index(severities, s), 0)
}

// convert turns a Grype report into an osv-scanner report. Each match keeps the
// highest severity and score of the vulnerability and its related records.
func convert(in io.Reader) (osvReport, error) {
	out := osvReport{Results: []osvResult{}}
	var doc grypeReport
	if err := json.NewDecoder(in).Decode(&doc); err != nil {
		return out, err
	}
	if doc.Descriptor.Name != "grype" || doc.Matches == nil {
		return out, errors.New("not a grype JSON report")
	}
	// The base image is a Linux distribution; not recognising it would mean its
	// packages were not looked up at all.
	if doc.Distro.Name == "" {
		return out, errors.New("grype did not identify the distribution of the image")
	}
	var packages []osvPackage
	for _, m := range *doc.Matches {
		if m.Artifact.Name == "" || m.Vulnerability.ID == "" {
			return out, errors.New("grype match without package name or vulnerability id")
		}
		var group osvGroup
		severity, score := 0, -1.0
		for _, v := range append([]grypeVuln{m.Vulnerability}, m.Related...) {
			if v.ID != "" && !slices.Contains(group.IDs, v.ID) {
				group.IDs = append(group.IDs, v.ID)
			}
			severity = max(severity, rank(v.Severity))
			for _, c := range v.CVSS {
				score = max(score, c.Metrics.BaseScore)
			}
		}
		if score >= 0 {
			group.MaxSeverity = strconv.FormatFloat(score, 'f', 1, 64)
		}
		vuln := osvVuln{ID: m.Vulnerability.ID}
		vuln.Database.Severity = severities[severity]
		packages = append(packages, osvPackage{
			Package:         osvName{Name: m.Artifact.Name},
			Groups:          []osvGroup{group},
			Vulnerabilities: []osvVuln{vuln},
		})
	}
	if len(packages) > 0 {
		out.Results = append(out.Results, osvResult{Packages: packages})
	}
	return out, nil
}

// checkSBOM returns the number of packages of an SPDX JSON document, or an error
// naming the required packages it lacks.
func checkSBOM(in io.Reader, required []string) (int, error) {
	var doc struct {
		Version  string    `json:"spdxVersion"`
		Packages []osvName `json:"packages"`
	}
	if err := json.NewDecoder(in).Decode(&doc); err != nil {
		return 0, err
	}
	if !strings.HasPrefix(doc.Version, "SPDX-") {
		return 0, errors.New("not an SPDX JSON document")
	}
	var missing []string
	for _, want := range required {
		if !slices.Contains(doc.Packages, osvName{Name: want}) {
			missing = append(missing, want)
		}
	}
	if len(missing) > 0 {
		return 0, fmt.Errorf("SBOM lacks %s", strings.Join(missing, ", "))
	}
	return len(doc.Packages), nil
}

func run(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: imagecheck grype2osv|sbom [flags]")
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	in := flags.String("in", "", "report to read")
	var out, require *string
	switch args[0] {
	case "grype2osv":
		out = flags.String("out", "", "osv-scanner format report to write")
	case "sbom":
		require = flags.String("require", "", "package names that must be listed, comma separated")
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 || *in == "" || out != nil && *out == "" || require != nil && *require == "" {
		return fmt.Errorf("%s: every flag is required and there are no other arguments", args[0])
	}
	f, err := os.Open(*in)
	if err != nil {
		return err
	}
	defer f.Close()
	if require != nil {
		n, err := checkSBOM(f, strings.Split(*require, ","))
		if err != nil {
			return fmt.Errorf("%s: %w", *in, err)
		}
		fmt.Fprintf(stdout, "%s: SPDX, %d packages, includes %s\n", *in, n, *require)
		return nil
	}
	report, err := convert(f)
	if err != nil {
		return fmt.Errorf("%s: %w", *in, err)
	}
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	return os.WriteFile(*out, data, 0o600)
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "imagecheck:", err)
		os.Exit(1)
	}
}
