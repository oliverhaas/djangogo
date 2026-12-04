// Package staticfiles finds, serves and collects static files, the counterpart
// of django.contrib.staticfiles. It imports the standard library and the
// module's internal JSON writer only.
//
// # Mapping from Django
//
// Django finds static files with two finders: FileSystemFinder searches the
// directories of STATICFILES_DIRS and AppDirectoriesFinder searches the
// static/ directory of every installed app. Here both kinds of location are a
// Source, and one Finder searches an ordered list of them. The first source
// that holds a path wins, so a project lists its own directories before the
// apps, as Django's default STATICFILES_FINDERS does:
//
//	STATICFILES_DIRS = ["/srv/assets"]             staticfiles.DirSource("/srv/assets")
//	STATICFILES_DIRS = [("downloads", "/srv/dl")]  a DirSource with Prefix "downloads"
//	the static/ directory of an app                staticfiles.Source{Name: label, FS: embedded}
//	finders.find(path)                             finder.Find(path)
//	finders.find(path, find_all=True)              finder.FindAll(path)
//	finder.list(ignore_patterns)                   finder.List(patterns...)
//	the serve view, staticfiles_urlpatterns()      staticfiles.Handler(staticURL, finder)
//	StaticFilesHandler (runserver)                 staticfiles.Middleware(staticURL, finder)
//	django.views.static.serve with document_root   staticfiles.Serve(documentRoot)
//	static(MEDIA_URL, document_root=MEDIA_ROOT)    urls.Static(mediaURL, staticfiles.Serve(mediaRoot), debug)
//	manage.py collectstatic                        staticfiles.Collect(finder, options)
//	manage.py findstatic                           staticfiles.FindStaticOutput(finder, ...)
//	STORAGES["staticfiles"]                        conf.Settings.StaticFilesStorage (STATICFILES_STORAGE), "static" or "manifest"
//	ManifestStaticFilesStorage                     staticfiles.NewManifest(root, staticURL), set as CollectOptions.Manifest
//	collectstatic --no-post-process                CollectOptions.Manifest left nil
//	staticfiles_storage.url(name), {% static %}    manifest.URL(name), templates.SetStaticURLFunc(manifest.URL)
//	load_manifest, save_manifest, read_manifest    manifest.Load(), manifest.Save(), manifest.Read()
//	hashed_files, manifest_hash                    manifest.Paths(), manifest.Hash()
//	manifest_strict, max_post_process_passes       Manifest.Strict, Manifest.MaxPasses
//	keep_intermediate_files, file_hash             Manifest.KeepIntermediateFiles, Manifest.FileHash
//	patterns                                       Manifest.Patterns, staticfiles.DefaultPatterns
//	support_js_module_import_aggregation           append staticfiles.JSModulePatterns to Manifest.Patterns
//	manifest_storage                               Manifest.Dir
//	FILE_UPLOAD_PERMISSIONS and ..._DIRECTORY_...  CollectOptions.FileMode, CollectOptions.DirMode
//
// An application built with djangogo.New wires this from its settings. With
// STATICFILES_STORAGE set to "manifest" (conf.StaticFilesStorageManifest),
// New loads the manifest of STATIC_ROOT as Application.StaticManifest and,
// unless DEBUG is on, passes its URL method to templates.SetStaticURLFunc, as
// Django's ManifestStaticFilesStorage returns the plain names under DEBUG. Its
// collectstatic command post-processes into that manifest unless
// --no-post-process is given, so {% static %} writes the new names at once.
// The command takes FileMode and DirMode from FILE_UPLOAD_PERMISSIONS and
// FILE_UPLOAD_DIRECTORY_PERMISSIONS and writes the failures of
// post-processing to its stderr.
//
// A source is an fs.FS, so an app can embed its static files in the binary. A
// directory on disk is a source with a Root, which is what lets the output
// name the absolute path of a file as Django does; a file of an embedded
// source is named "<source name>:<path>".
//
// # Differences from Django
//
// Django's serve view answers 404 unless DEBUG is on. Handler has no such
// switch: the caller decides whether to mount it. It also answers 405 to
// methods other than GET and HEAD, where Django's view ignores the method.
//
// Collect copies or links into a directory. With Link, a file of an embedded
// source is copied, because it has no path to link to. Storage backends are
// not part of this package, and neither are the confirmation prompt and the
// argument parsing of the collectstatic command, which belong to the caller.
//
// Post-processing is not a storage class but the Manifest option of Collect;
// it writes the hashed copies and the manifest into the static root. Its
// patterns are Django's, with two changes that Go's regexp syntax needs: a
// closing quote that Django matches with a backreference is spelled out as
// alternatives, and the flags of re.IGNORECASE are written into each pattern
// as (?i). A dry run leaves the manifest in memory alone, where Django empties
// it, and a failed run keeps the previous mapping. Manifest.URL takes a file
// path as it is and returns a percent-encoded URL, where Django decodes the
// name and returns the URL decoded, so a file whose name holds a "%" or a
// space resolves to a working URL. Post-processing likewise names the hashed
// copy of a file after its path as it is, where Django decodes the path
// first; a reference inside a CSS or JavaScript file is a URL and is decoded
// as in Django.
//
// Django reports a misconfigured STATICFILES_DIRS through its system checks.
// Here a directory that does not exist is an empty source, a prefix may end
// with a slash, and Collect itself refuses a STATIC_ROOT that is also a source.
package staticfiles
