package djangogo

// Django's version tests check get_version and get_version_tuple, which turn
// a version tuple such as (1, 4, 0, "alpha", 1) into "1.4a1" and add a git
// changeset to a development version. The version of Djan-Go-Go is the
// semantic version string Version; there is no version tuple and no git
// changeset.
//
// No Go counterpart: tests/version/tests.py::VersionTests.test_development: no version tuple
// No Go counterpart: tests/version/tests.py::VersionTests.test_development_no_file: no version tuple
// No Go counterpart: tests/version/tests.py::VersionTests.test_releases: no version tuple
// No Go counterpart: tests/version/tests.py::VersionTests.test_get_version_tuple: no version tuple
// No Go counterpart: tests/version/tests.py::VersionTests.test_get_version_invalid_version: no version tuple
