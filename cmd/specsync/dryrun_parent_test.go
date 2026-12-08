package main

import "testing"

func TestIsParentReadLetsOnlyTheParentQueryThrough(t *testing.T) {
	read := []string{"api", "graphql", "-f", "query=\n\t\tquery($owner: String!) { repository(owner: $owner) { issue(number: 1) { parent { url } } } }"}
	if !isParentRead(read) {
		t.Error("the parent query is read-only")
	}
	write := []string{"api", "graphql", "-f", "query=mutation { addSubIssue(input: {}) { clientMutationId } }"}
	if isParentRead(write) {
		t.Error("a mutation is never let through")
	}
}
