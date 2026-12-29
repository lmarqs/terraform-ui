# Phantom changes: updates that differ only in null against an absent field
# starts at: Phantom Changes
# plan: plan-phantom.json
resize 80 20
wait ready
sleep 300ms

# Open phantom change detection
key P
wait ready
sleep 1.5s

# Scroll through phantom results
key down
sleep 300ms
key down
sleep 300ms
key down
sleep 500ms

# Inspect a phantom change
key enter
sleep 2s
