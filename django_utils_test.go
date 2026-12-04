package djangogo_test

// Tests of Django's utils_tests that cover Python mechanics and have no
// Go package to live in. Each one is a "No Go counterpart" mark.
//
// django.utils.functional: lazy proxies of translated strings, cached_property
// and classproperty are Python descriptors. A Go method computes its value
// directly or keeps it in a field, and there is no translation (i18n is out of
// scope).
//
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_base_class: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_base_class_override: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_object_to_string: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_cached_property: cached_property descriptor
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_cached_property_auto_name: cached_property descriptor
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_cached_property_reuse_different_names: cached_property descriptor
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_cached_property_reuse_same_name: cached_property descriptor
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_cached_property_set_name_not_called: cached_property descriptor
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_add_int: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_add_list: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_add_str: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_mod_int: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_mod_str: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_mul_int: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_mul_list: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_mul_str: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_format: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_equality: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_repr_text: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_repr_int: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_repr_bytes: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_regular_method: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_bytes_and_str_result_classes: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_str_cast_mixed_result_types: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_lazy_str_cast_mixed_bytes_result_types: lazy proxy object
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_classproperty_getter: classproperty descriptor
// No Go counterpart: tests/utils_tests/test_functional.py::FunctionalTests.test_classproperty_override_getter: classproperty descriptor
//
// django.utils.hashable.make_hashable turns dicts and lists into tuples so
// that Python can hash them. Go compares values with == or reflect.DeepEqual
// and has no hash protocol to satisfy.
//
// No Go counterpart: tests/utils_tests/test_hashable.py::TestHashable.test_equal: Python hash protocol
// No Go counterpart: tests/utils_tests/test_hashable.py::TestHashable.test_count_equal: Python hash protocol
// No Go counterpart: tests/utils_tests/test_hashable.py::TestHashable.test_unhashable: Python hash protocol
//
// django.utils.inspect reads the signature of a Python function at run time
// (positional, keyword, *args and **kwargs parameters) to decide how to call
// it. A Go function has a static signature that the compiler checks.
//
// No Go counterpart: tests/utils_tests/test_inspect.py::TestInspectMethods.test_get_callable_parameters: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::TestInspectMethods.test_get_func_full_args_no_arguments: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::TestInspectMethods.test_get_func_full_args_one_argument: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::TestInspectMethods.test_get_func_full_args_all_arguments_method: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::TestInspectMethods.test_get_func_full_args_all_arguments_classmethod: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::TestInspectMethods.test_func_accepts_var_args_has_var_args: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::TestInspectMethods.test_func_accepts_var_args_no_var_args: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::TestInspectMethods.test_method_has_no_args: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::TestInspectMethods.test_func_supports_parameter: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::TestInspectMethods.test_func_accepts_kwargs: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::TestInspectMethods.test_func_accepts_kwargs_deferred_annotations: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::IsModuleLevelFunctionTestCase.test_builtin: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::IsModuleLevelFunctionTestCase.test_from_module: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::IsModuleLevelFunctionTestCase.test_private_function: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::IsModuleLevelFunctionTestCase.test_coroutine: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::IsModuleLevelFunctionTestCase.test_method: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::IsModuleLevelFunctionTestCase.test_unbound_method: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::IsModuleLevelFunctionTestCase.test_lambda: Python function signatures
// No Go counterpart: tests/utils_tests/test_inspect.py::IsModuleLevelFunctionTestCase.test_class_and_static_method: Python function signatures
//
// django.utils.functional.LazyObject and SimpleLazyObject proxy every Python
// operator (attribute access, comparison, len, iteration, copy, pickle) to an
// object built on first use, such as request.user. A Go value is built
// explicitly, or behind a sync.OnceValue, and pickling is out of scope.
//
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_getattribute: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_getattr: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_getattr_falsey: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_setattr: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_setattr2: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_delattr: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_cmp: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_lt: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_gt: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_bytes: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_text: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_bool: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_dir: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_len: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_class: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_hash: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_contains: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_getitem: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_setitem: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_delitem: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_iter: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_pickle: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_copy_list: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_copy_list_no_evaluation: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_copy_class: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_copy_class_no_evaluation: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_deepcopy_list: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_deepcopy_list_no_evaluation: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_deepcopy_class: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::LazyObjectTestCase.test_deepcopy_class_no_evaluation: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::SimpleLazyObjectTestCase.test_repr: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::SimpleLazyObjectTestCase.test_add: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::SimpleLazyObjectTestCase.test_radd: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::SimpleLazyObjectTestCase.test_trace: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::SimpleLazyObjectTestCase.test_none: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::SimpleLazyObjectTestCase.test_dict: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::SimpleLazyObjectTestCase.test_list_set: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::SimpleLazyObjectPickleTestCase.test_pickle_with_reduce: lazy proxy object
// No Go counterpart: tests/utils_tests/test_lazyobject.py::SimpleLazyObjectPickleTestCase.test_pickle_model: lazy proxy object
//
// No Go counterpart: tests/utils_tests/test_simplelazyobject.py::TestUtilsSimpleLazyObjectDjangoTestCase.test_pickle: pickling a lazy proxy object
//
// django.utils.module_loading imports Python modules by dotted path, from
// eggs and zip files, and autodiscovers the admin, tasks and other modules of
// each installed app. Go has no run time imports: a package is linked into the
// program and registers its models, admins and commands explicitly.
//
// No Go counterpart: tests/utils_tests/test_module_loading.py::DefaultLoader.test_loader: Python import machinery
// No Go counterpart: tests/utils_tests/test_module_loading.py::DefaultLoader.test_has_sumbodule_with_dotted_path: Python import machinery
// No Go counterpart: tests/utils_tests/test_module_loading.py::EggLoader.test_shallow_loader: Python import machinery
// No Go counterpart: tests/utils_tests/test_module_loading.py::EggLoader.test_deep_loader: Python import machinery
// No Go counterpart: tests/utils_tests/test_module_loading.py::ModuleImportTests.test_import_string: Python import machinery
// No Go counterpart: tests/utils_tests/test_module_loading.py::AutodiscoverModulesTestCase.test_autodiscover_modules_found: Python import machinery
// No Go counterpart: tests/utils_tests/test_module_loading.py::AutodiscoverModulesTestCase.test_autodiscover_modules_not_found: Python import machinery
// No Go counterpart: tests/utils_tests/test_module_loading.py::AutodiscoverModulesTestCase.test_autodiscover_modules_found_but_bad_module: Python import machinery
// No Go counterpart: tests/utils_tests/test_module_loading.py::AutodiscoverModulesTestCase.test_autodiscover_modules_several_one_bad_module: Python import machinery
// No Go counterpart: tests/utils_tests/test_module_loading.py::AutodiscoverModulesTestCase.test_autodiscover_modules_several_found: Python import machinery
// No Go counterpart: tests/utils_tests/test_module_loading.py::AutodiscoverModulesTestCase.test_autodiscover_modules_several_found_with_registry: Python import machinery
// No Go counterpart: tests/utils_tests/test_module_loading.py::AutodiscoverModulesTestCase.test_validate_registry_keeps_intact: Python import machinery
// No Go counterpart: tests/utils_tests/test_module_loading.py::AutodiscoverModulesTestCase.test_validate_registry_resets_after_erroneous_module: Python import machinery
// No Go counterpart: tests/utils_tests/test_module_loading.py::AutodiscoverModulesTestCase.test_validate_registry_resets_after_missing_module: Python import machinery
//
// django.utils.connection.BaseConnectionHandler is the lazy, per-thread
// registry of Python database and cache connections. djangogo opens one
// *orm.DB with its connection pool per alias of Settings.Databases when the
// Application starts (Application.Database).
//
// No Go counterpart: tests/utils_tests/test_connection.py::BaseConnectionHandlerTests.test_create_connection: no lazy connection handler
// No Go counterpart: tests/utils_tests/test_connection.py::BaseConnectionHandlerTests.test_all_initialized_only: no lazy connection handler

// django.utils.deconstruct: the deconstructible class decorator records the
// arguments of a Python constructor and the import path of the class for the
// migration writer. A Go value has no constructor call to record; the
// migration writer renders a Go value as a Go literal.
//
// No Go counterpart: tests/utils_tests/test_deconstruct.py::DeconstructibleTests.test_deconstruct: no deconstructible class decorator
// No Go counterpart: tests/utils_tests/test_deconstruct.py::DeconstructibleTests.test_deconstruct_with_path: no deconstructible class decorator
// No Go counterpart: tests/utils_tests/test_deconstruct.py::DeconstructibleTests.test_deconstruct_child: no deconstructible class decorator
// No Go counterpart: tests/utils_tests/test_deconstruct.py::DeconstructibleTests.test_deconstruct_child_with_path: no deconstructible class decorator
// No Go counterpart: tests/utils_tests/test_deconstruct.py::DeconstructibleTests.test_invalid_path: no deconstructible class decorator
// No Go counterpart: tests/utils_tests/test_deconstruct.py::DeconstructibleTests.test_parent_invalid_path: no deconstructible class decorator

// django.utils.decorators: decorator_from_middleware turns a middleware class
// into a view decorator. A Go middleware is a func(http.Handler)
// http.Handler, which wraps one view the same way it wraps the whole site,
// so there is nothing to adapt. There is no TemplateResponse that renders
// after the middleware.
//
// No Go counterpart: tests/utils_tests/test_decorators.py::DecoratorFromMiddlewareTests.test_process_view_middleware: a Go middleware wraps a view directly
// No Go counterpart: tests/utils_tests/test_decorators.py::DecoratorFromMiddlewareTests.test_callable_process_view_middleware: a Go middleware wraps a view directly
// No Go counterpart: tests/utils_tests/test_decorators.py::DecoratorFromMiddlewareTests.test_full_dec_normal: a Go middleware wraps a view directly
// No Go counterpart: tests/utils_tests/test_decorators.py::DecoratorFromMiddlewareTests.test_full_dec_templateresponse: no deferred TemplateResponse rendering
