from django.urls import path

from . import views

app_name = "blog"

urlpatterns = [
    path("hello/", views.hello, name="hello"),
    path("api/posts/", views.api_posts, name="api_posts"),
    path("stats/", views.stats, name="stats"),
    path("posts/", views.PostListView.as_view(), name="post_list"),
    path("posts/<int:pk>/", views.PostDetailView.as_view(), name="post_detail"),
    path("posts/<int:pk>/comments/", views.add_comment, name="add_comment"),
]
