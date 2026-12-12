# Authoritative: a label created in the UI and not listed here is removed on apply. Every live
# label is declared: GitHub's defaults, the ones Dependabot creates for its pull requests, the two
# `merge:` labels scripts/ready-for-merge.sh sets, and the rest made by hand (docker, security,
# priority, audit, cursor).
locals {
  labels = {
    "bug"                      = { color = "d73a4a", description = "Something isn't working" }
    "dependencies"             = { color = "0366d6", description = "Pull requests that update a dependency file" }
    "documentation"            = { color = "0075ca", description = "Improvements or additions to documentation" }
    "duplicate"                = { color = "cfd3d7", description = "This issue or pull request already exists" }
    "enhancement"              = { color = "a2eeef", description = "New feature or request" }
    "github_actions"           = { color = "000000", description = "Pull requests that update GitHub Actions code" }
    "go"                       = { color = "16e2e2", description = "Pull requests that update go code" }
    "good first issue"         = { color = "7057ff", description = "Good for newcomers" }
    "help wanted"              = { color = "008672", description = "Extra attention is needed" }
    "invalid"                  = { color = "e4e669", description = "This doesn't seem right" }
    "merge: merge commit"      = { color = "0366d6", description = "Merge with a merge commit (stacked PR)" }
    "merge: squash"            = { color = "2ea44f", description = "Squash merge" }
    "docker"                   = { color = "21ceff", description = "Pull requests that update docker code" }
    "audit: 2026-11"           = { color = "5319e7", description = "Finding of the 2026-11-21 engineering audit" }
    "cursor-live-verification" = { color = "C5DEF5", description = "Needs a live Cursor run; unscheduled until a Cursor licence is available" }
    "priority: P0"             = { color = "B60205", description = "Highest priority" }
    "priority: P1"             = { color = "b60205", description = "Fix in the next patch release" }
    "priority: P2"             = { color = "d93f0b", description = "Fix in the next minor release" }
    "priority: P3"             = { color = "fbca04", description = "Worth doing; next minor or later" }
    "priority: P4"             = { color = "c2e0c6", description = "Low; when convenient" }
    "security"                 = { color = "ee0701", description = "Security or privacy" }
    "question"                 = { color = "d876e3", description = "Further information is requested" }
    "wontfix"                  = { color = "ffffff", description = "This will not be worked on" }
  }
}

resource "github_issue_labels" "ynh" {
  repository = github_repository.ynh.name

  dynamic "label" {
    for_each = local.labels
    content {
      name        = label.key
      color       = label.value.color
      description = label.value.description
    }
  }
}
