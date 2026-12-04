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
//
// django.utils.numberformat: format() places the decimal separator and the
// thousands groups of a locale. Localization is out of scope; the filters
// floatformat and intcomma format numbers and have their own ported tests.
//
// No Go counterpart: tests/utils_tests/test_numberformat.py::TestNumberFormat.test_format_number: number localization is out of scope
// No Go counterpart: tests/utils_tests/test_numberformat.py::TestNumberFormat.test_format_string: number localization is out of scope
// No Go counterpart: tests/utils_tests/test_numberformat.py::TestNumberFormat.test_large_number: number localization is out of scope
// No Go counterpart: tests/utils_tests/test_numberformat.py::TestNumberFormat.test_float_numbers: number localization is out of scope
// No Go counterpart: tests/utils_tests/test_numberformat.py::TestNumberFormat.test_decimal_numbers: number localization is out of scope
// No Go counterpart: tests/utils_tests/test_numberformat.py::TestNumberFormat.test_decimal_subclass: number localization is out of scope
// No Go counterpart: tests/utils_tests/test_numberformat.py::TestNumberFormat.test_empty: number localization is out of scope
//
// django.utils.lorem_ipsum: the lorem tag comes from pongo2, whose generator
// differs from Django's (fidelity/render_test.go). A port needs Django's
// word lists and generator in templates and a lorem tag that uses them.
//
// TODO-PORT: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_negative_words: the lorem tag is pongo2's; Django's generator is not ported
// TODO-PORT: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_same_or_less_common_words: the lorem tag is pongo2's; Django's generator is not ported
// TODO-PORT: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_common_words_in_string: the lorem tag is pongo2's; Django's generator is not ported
// TODO-PORT: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_more_words_than_common: the lorem tag is pongo2's; Django's generator is not ported
// TODO-PORT: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_common_large_number_of_words: the lorem tag is pongo2's; Django's generator is not ported
// TODO-PORT: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_not_common_words: the lorem tag is pongo2's; Django's generator is not ported
// TODO-PORT: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_sentence_starts_with_capital: the lorem tag is pongo2's; Django's generator is not ported
// TODO-PORT: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_sentence: the lorem tag is pongo2's; Django's generator is not ported
// TODO-PORT: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_sentence_ending: the lorem tag is pongo2's; Django's generator is not ported
// TODO-PORT: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_paragraph: the lorem tag is pongo2's; Django's generator is not ported
// TODO-PORT: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_paragraphs_not_common: the lorem tag is pongo2's; Django's generator is not ported
// TODO-PORT: tests/utils_tests/test_lorem_ipsum.py::LoremIpsumTests.test_paragraphs: the lorem tag is pongo2's; Django's generator is not ported
//
// django.utils.termcolors: the management commands print no colors, so
// there is no DJANGO_COLORS palette to parse. A port needs colorize and
// parse_color_setting plus the styles of BaseCommand.
//
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_empty_string: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_simple_palette: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_fg: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_fg_bg: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_fg_opts: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_fg_bg_opts: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_override_palette: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_override_nocolor: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_reverse_override: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_multiple_roles: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_override_with_multiple_roles: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_empty_definition: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_empty_options: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_bad_palette: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_bad_role: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_bad_color: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_bad_option: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_role_case: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_color_case: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_opts_case: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_colorize_empty_text: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_colorize_reset: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_colorize_fg_bg: commands have no color styles yet
// TODO-PORT: tests/utils_tests/test_termcolors.py::TermColorTests.test_colorize_opts: commands have no color styles yet
//
// django.utils.datastructures: Python containers. Go code uses the standard
// library types: net/url.Values for MultiValueDict and net/http.Header for
// CaseInsensitiveMapping.
//
// No Go counterpart: tests/utils_tests/test_datastructures.py::OrderedSetTests.test_init_with_iterable: Python's OrderedSet; Go code keeps a slice and a map
// No Go counterpart: tests/utils_tests/test_datastructures.py::OrderedSetTests.test_remove: Python's OrderedSet; Go code keeps a slice and a map
// No Go counterpart: tests/utils_tests/test_datastructures.py::OrderedSetTests.test_discard: Python's OrderedSet; Go code keeps a slice and a map
// No Go counterpart: tests/utils_tests/test_datastructures.py::OrderedSetTests.test_reversed: Python's OrderedSet; Go code keeps a slice and a map
// No Go counterpart: tests/utils_tests/test_datastructures.py::OrderedSetTests.test_contains: Python's OrderedSet; Go code keeps a slice and a map
// No Go counterpart: tests/utils_tests/test_datastructures.py::OrderedSetTests.test_bool: Python's OrderedSet; Go code keeps a slice and a map
// No Go counterpart: tests/utils_tests/test_datastructures.py::OrderedSetTests.test_len: Python's OrderedSet; Go code keeps a slice and a map
// No Go counterpart: tests/utils_tests/test_datastructures.py::OrderedSetTests.test_repr: Python's OrderedSet; Go code keeps a slice and a map
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_repr: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_multivaluedict: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_appendlist: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_copy: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_deepcopy: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_pickle: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_dict_translation: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_getlist_doesnt_mutate: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_internal_getlist_does_mutate: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_getlist_default: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_getlist_none_empty_values: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_setitem: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_setdefault: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_update_too_many_args: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_update_no_args: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_update_dict_arg: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_update_multivaluedict_arg: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_update_kwargs: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_update_with_empty_iterable: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_update_with_iterable_of_pairs: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::MultiValueDictTests.test_update_raises_correct_exceptions: request data is net/url.Values from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::ImmutableListTests.test_sort: Python's immutable tuple subclass; Go has no such list
// No Go counterpart: tests/utils_tests/test_datastructures.py::ImmutableListTests.test_custom_warning: Python's immutable tuple subclass; Go has no such list
// No Go counterpart: tests/utils_tests/test_datastructures.py::DictWrapperTests.test_dictwrapper: the qn_ quoting of Python % formatting in db types; Go builds the column types in code
// No Go counterpart: tests/utils_tests/test_datastructures.py::CaseInsensitiveMappingTests.test_create_with_invalid_values: headers are net/http.Header from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::CaseInsensitiveMappingTests.test_create_with_invalid_key: headers are net/http.Header from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::CaseInsensitiveMappingTests.test_list: headers are net/http.Header from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::CaseInsensitiveMappingTests.test_dict: headers are net/http.Header from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::CaseInsensitiveMappingTests.test_repr: headers are net/http.Header from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::CaseInsensitiveMappingTests.test_str: headers are net/http.Header from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::CaseInsensitiveMappingTests.test_equal: headers are net/http.Header from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::CaseInsensitiveMappingTests.test_items: headers are net/http.Header from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::CaseInsensitiveMappingTests.test_copy: headers are net/http.Header from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::CaseInsensitiveMappingTests.test_getitem: headers are net/http.Header from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::CaseInsensitiveMappingTests.test_in: headers are net/http.Header from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::CaseInsensitiveMappingTests.test_del: headers are net/http.Header from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::CaseInsensitiveMappingTests.test_set: headers are net/http.Header from the standard library
// No Go counterpart: tests/utils_tests/test_datastructures.py::DeferredSubDictTests.test_basic: a Python mapping that reads a sub-dict on access; Go code reads the map
// No Go counterpart: tests/utils_tests/test_datastructures.py::DeferredSubDictTests.test_reflects_changes_in_parent: a Python mapping that reads a sub-dict on access; Go code reads the map
// No Go counterpart: tests/utils_tests/test_datastructures.py::DeferredSubDictTests.test_missing_deferred_key_raises_keyerror: a Python mapping that reads a sub-dict on access; Go code reads the map
// No Go counterpart: tests/utils_tests/test_datastructures.py::DeferredSubDictTests.test_missing_child_key_raises_keyerror: a Python mapping that reads a sub-dict on access; Go code reads the map
// No Go counterpart: tests/utils_tests/test_datastructures.py::DeferredSubDictTests.test_child_not_a_dict_raises_typeerror: a Python mapping that reads a sub-dict on access; Go code reads the map
