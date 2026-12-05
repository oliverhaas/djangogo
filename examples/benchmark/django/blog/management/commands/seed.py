from datetime import UTC, datetime, timedelta
from typing import Any

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand, CommandParser
from django.db import transaction

from blog.models import Author, Comment, Post, Tag

AUTHORS = 100
TAGS = 20
POSTS = 5000
COMMENTS_PER_POST = 4
START = datetime(2026, 1, 1, tzinfo=UTC)
PARAGRAPH = (
    "The quick brown fox jumps over the lazy dog while the benchmark measures how long the "
    "framework takes to turn a request into a response. Each post carries a few paragraphs of "
    "plain text, so the templates have real work to do when they truncate and format the body."
)


class Command(BaseCommand):
    help = "Replace the blog data with the fixed benchmark data set and create the admin user."

    def add_arguments(self, parser: CommandParser) -> None:
        parser.add_argument("--admin-password", default="admin-bench")

    @transaction.atomic
    def handle(self, *args: Any, **options: Any) -> None:
        Comment.objects.all().delete()
        Post.objects.all().delete()
        Tag.objects.all().delete()
        Author.objects.all().delete()

        authors = Author.objects.bulk_create(
            Author(name=f"Author {i:03d}", email=f"author{i}@example.com")
            for i in range(1, AUTHORS + 1)
        )
        tags = Tag.objects.bulk_create(
            Tag(name=f"tag-{j:02d}") for j in range(1, TAGS + 1)
        )
        posts = Post.objects.bulk_create(
            (
                Post(
                    title=f"Post {k}",
                    slug=f"post-{k}",
                    author=authors[(k - 1) % AUTHORS],
                    body="\n\n".join([PARAGRAPH] * (k % 3 + 1)),
                    published=k % 10 != 0,
                    created_at=START + timedelta(minutes=k),
                )
                for k in range(1, POSTS + 1)
            ),
            batch_size=1000,
        )
        Post.tags.through.objects.bulk_create(
            (
                Post.tags.through(post=post, tag=tags[(k + offset) % TAGS])
                for k, post in enumerate(posts)
                for offset in (0, 7, 13)
            ),
            batch_size=5000,
        )
        Comment.objects.bulk_create(
            (
                Comment(
                    post=post, name=f"Reader {c}", body=f"A comment on {post.title}."
                )
                for post in posts
                for c in range(1, COMMENTS_PER_POST + 1)
            ),
            batch_size=5000,
        )

        user_model = get_user_model()
        user_model.objects.filter(username="admin").delete()
        user_model.objects.create_superuser(
            "admin", "admin@example.com", options["admin_password"]
        )
        self.stdout.write(
            f"Seeded {AUTHORS} authors, {TAGS} tags, {POSTS} posts and {POSTS * COMMENTS_PER_POST} comments."
        )
