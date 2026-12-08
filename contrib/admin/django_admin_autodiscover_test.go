package admin_test

// No Go counterpart: tests/admin_autodiscover/tests.py::AdminAutoDiscoverTests.test_double_call_autodiscover: autodiscover imports the admin module of each app, and the test checks that a second import raises the error of the first. A Go app registers its models in RegisterAdmin, which the application calls once at startup. No module is imported at run time.
