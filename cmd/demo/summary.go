package main

import (
	"fmt"
	"sort"

	"questionclusters/internal/domain"
)

func printSummary(project *domain.Project, scenario string) {
	fmt.Printf("scenario=%s clusters=%d questions=%d archived=%d links=%d threshold=%.2f\n",
		scenario, len(project.Clusters), len(project.Questions),
		len(project.Archived), len(project.Links), project.Threshold.Similarity)

	clusters := append([]domain.Cluster(nil), project.Clusters...)
	sort.SliceStable(clusters, func(i, j int) bool {
		if clusters[i].CourseID != clusters[j].CourseID {
			return clusters[i].CourseID < clusters[j].CourseID
		}
		return clusters[i].ID < clusters[j].ID
	})
	for _, current := range clusters {
		name := current.AutoName
		if current.ManualName != "" {
			name = current.ManualName
		}
		fmt.Printf("- %s [%s] %s members=%v rep=%s\n",
			current.ID, current.Kind, name, current.QuestionIDs, current.RepresentativeID)
		for _, basis := range current.SplitBasis {
			fmt.Printf("    splitBasis source=%s context=%s sub=%s members=%v\n",
				basis.Source, basis.Context, basis.SubConcept, basis.MemberIDs)
		}
	}
	for _, link := range project.Links {
		fmt.Printf("link %s(%s) ~ %s(%s) score=%.2f [旁证]\n",
			link.QuestionID, link.CourseID, link.OtherID, link.OtherCourse, link.Score)
	}
	fmt.Println("saved:", projectPath)
}
