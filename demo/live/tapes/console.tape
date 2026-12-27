# Console: evaluate expressions against a real state
# starts at: Console
wait view Home
key ~
wait view Enter evaluate
sleep 700ms
type local.subnets
sleep 300ms
key enter
wait view us-east-1c
sleep 1800ms
type length(local.zones)
sleep 300ms
key enter
wait view │3 │
sleep 3s
