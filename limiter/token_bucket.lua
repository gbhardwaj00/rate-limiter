-- KEYS[1] = bucket key
-- ARGV[1] = capacity, ARGV[2] = refill per minute, ARGV[3] = now (ms)
local key = KEYS[1]
local capacity = tonumber(ARGV[1])
local refillPerMinute = tonumber(ARGV[2])
local now = tonumber(ARGV[3])

local tokens = redis.call("HGET", key, "tokens")

local timePerToken = math.floor(60000 / refillPerMinute)

return {capacity, refillPerMinute, timePerToken, now}
