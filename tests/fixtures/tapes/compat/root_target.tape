# Scenario: tfui -target module.net gives every plan of the session that target
#
# The integration test launches the full TUI with a root -target flag. Plan shows no row
# pinned, and a pin adds to the target instead of replacing it.

wait ready
key p
wait view aws_instance.web
assert view [ ] + aws_instance.web
key space
wait view [*]
key ctrl+r
wait view aws_instance.web
