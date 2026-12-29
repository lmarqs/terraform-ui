wait ready
resize 110 40
key p
wait view aws_instance.node_00
wait ready
key a
wait view Are you sure
assert view Plan: 3 to add, 12 to change, 3 to destroy
assert view Overall risk: medium
assert view Destroys or replaces:
assert view aws_instance.node_00
assert view aws_instance.node_01
assert view aws_instance.node_03
key y
