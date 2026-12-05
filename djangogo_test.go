package djangogo

// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_code_locator: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_module_name_to_file_path_package: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_module_name_to_file_path_module: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_get_path_and_line_class: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_get_path_and_line_func: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_get_path_and_line_method: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_get_path_and_line_cached_property: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_get_path_and_line_forwarded_import: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_get_path_and_line_wildcard_import: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_get_path_and_line_forwarded_import_module: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_get_branch_stable: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_get_branch_latest: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_github_linkcode_resolve_unspecified_domain: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_github_linkcode_resolve_unspecified_info: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_github_linkcode_resolve_not_found: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_github_linkcode_resolve_link_to_object: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_github_linkcode_resolve_link_to_class_older_version: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.
// No Go counterpart: tests/sphinx/test_github_links.py::GitHubLinkTests.test_import_error: the test checks the Sphinx extension that links Django's documentation to its source on GitHub; djangogo's documentation is Go doc, which pkg.go.dev links to the source.

import "testing"

func TestVersionIsSet(t *testing.T) {
	if Version == "" {
		t.Fatal("Version must not be empty")
	}
}
