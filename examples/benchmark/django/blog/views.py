from typing import Any

from django.db.models import Count, Q, QuerySet
from django.http import HttpRequest, HttpResponse, JsonResponse
from django.shortcuts import get_object_or_404, redirect, render
from django.views.decorators.http import require_GET, require_POST
from django.views.generic import DetailView, ListView

from .forms import CommentForm
from .models import Author, Comment, Post

PAGE_SIZE = 20
DETAIL_COMMENTS = 10


@require_GET
def hello(request: HttpRequest) -> HttpResponse:
    return HttpResponse("Hello, world!", content_type="text/plain")


@require_GET
def api_posts(request: HttpRequest) -> JsonResponse:
    posts = (
        Post.objects.filter(published=True)
        .select_related("author")
        .prefetch_related("tags")[:PAGE_SIZE]
    )
    data = [
        {
            "id": post.pk,
            "title": post.title,
            "slug": post.slug,
            "author": post.author.name,
            "tags": [tag.name for tag in post.tags.all()],
            "created_at": post.created_at.isoformat(),
        }
        for post in posts
    ]
    return JsonResponse({"posts": data})


@require_GET
def stats(request: HttpRequest) -> JsonResponse:
    authors = Author.objects.annotate(
        post_count=Count("posts", filter=Q(posts__published=True))
    ).order_by("-post_count", "name")[:10]
    totals = Post.objects.aggregate(
        posts=Count("id"), published=Count("id", filter=Q(published=True))
    )
    return JsonResponse(
        {
            "top_authors": [
                {"name": author.name, "posts": author.post_count} for author in authors
            ],
            "posts": totals["posts"],
            "published": totals["published"],
            "comments": Comment.objects.count(),
        }
    )


class PostListView(ListView):
    template_name = "blog/post_list.html"
    context_object_name = "posts"
    paginate_by = PAGE_SIZE

    def get_queryset(self) -> QuerySet[Post]:
        return Post.objects.filter(published=True).select_related("author")


class PostDetailView(DetailView):
    template_name = "blog/post_detail.html"
    context_object_name = "post"
    queryset = Post.objects.select_related("author").prefetch_related("tags")

    def get_context_data(self, **kwargs: Any) -> dict[str, Any]:
        context = super().get_context_data(**kwargs)
        context["comments"] = self.object.comments.all()[:DETAIL_COMMENTS]
        context["form"] = CommentForm()
        return context


@require_POST
def add_comment(request: HttpRequest, pk: int) -> HttpResponse:
    post = get_object_or_404(
        Post.objects.select_related("author").prefetch_related("tags"), pk=pk
    )
    form = CommentForm(request.POST)
    if form.is_valid():
        comment = form.save(commit=False)
        comment.post = post
        comment.save()
        return redirect(post)
    context = {
        "post": post,
        "comments": post.comments.all()[:DETAIL_COMMENTS],
        "form": form,
    }
    return render(request, "blog/post_detail.html", context, status=400)
