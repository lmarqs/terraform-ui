wait ready
key p
wait view aws_instance.web
key space
wait view [*]
key ctrl+p
wait view [pinned]
key q
wait view Home
key p
wait view aws_instance.web
assert view [*]
assert view [pinned]
key ctrl+u
wait view aws_s3_bucket.data
key q
wait view Home
key s
wait view aws_instance.web
key space
wait view [*]
key ctrl+p
wait view [pinned]
key q
wait view Home
key s
wait view aws_instance.web
assert view [*]
assert view [pinned]
key ctrl+u
wait view aws_s3_bucket.data
