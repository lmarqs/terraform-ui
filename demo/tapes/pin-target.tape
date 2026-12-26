# Pin and target: pin specific resources, then review a plan of only those
resize 80 20
wait ready
sleep 300ms

# Open plan
key p
wait ready
sleep 1s

# Pin first resource
key space
sleep 400ms

# Move down and pin another
key down
sleep 200ms
key down
sleep 200ms
key space
sleep 400ms

# Move down more, pin a third
key down
sleep 200ms
key down
sleep 200ms
key space
sleep 800ms

# Ask to apply: the targeted plan shows, with nothing applied yet
key a
sleep 1.5s
