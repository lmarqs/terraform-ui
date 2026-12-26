wait ready
key s
wait view aws_instance.web
key enter
wait view i-abc123
key q
assert view aws_instance.web
assert view aws_s3_bucket.data
key j
key d
assert view Remove aws_s3_bucket.data
