wait ready
resize 90 18
key p
wait ready
assert view [1/16]
key pgdown
wait ready
assert view [8/16]
assert view aws_instance.node_07
key pgdown
wait ready
assert view [15/16]
assert view aws_instance.node_14
key pgup
wait ready
assert view [8/16]
key pgdown
wait ready
key pgdown
wait ready
assert view [16/16]
assert view aws_instance.node_15
key home
wait ready
assert view [1/16]
assert view aws_instance.node_00
key end
wait ready
assert view [16/16]
key R
wait ready
assert view [1/16]
key pgdown
wait ready
assert view [3/16]
assert view aws_instance.node_01
assert view aws_instance.node_03
key pgdown
wait ready
assert view [4/16]
assert view aws_instance.node_02
key pgup
wait ready
assert view [3/16]
key end
wait ready
assert view [16/16]
assert view aws_instance.node_15
key home
wait ready
assert view [1/16]
assert view aws_instance.node_00
key q
wait ready
