-- KEYS[1] = bucket key
-- ARGV[1] = capacity, ARGV[2] = refill per minute, ARGV[3] = now (ms)
local key = KEYS[1]
local capacity = tonumber(ARGV[1])
local refillPerMinute = tonumber(ARGV[2])
local now = tonumber(ARGV[3])

local bucket = redis.call("HMGET", key, "tokens", "last_refill")
local tokens
local lastRefillTime
if not bucket[1] then 
    tokens = capacity
    lastRefillTime = now
else
    tokens = tonumber(bucket[1])
    lastRefillTime = tonumber(bucket[2])
end

local elapsed = now - lastRefillTime
local timePerToken = math.floor(60000 / refillPerMinute)
if elapsed > 0 then
    local tokensToAdd = math.floor(elapsed/timePerToken)
    tokens = tokens + tokensToAdd
    lastRefillTime = lastRefillTime + tokensToAdd * timePerToken
end

if tokens >= capacity then
    tokens = capacity
    lastRefillTime = now
end

if tokens >= 1 then
    tokens = tokens - 1
    redis.call("HSET", key, "tokens", tokens, "last_refill", lastRefillTime)
    redis.call("PEXPIRE", key, capacity * timePerToken)
    return {1, tokens}
else
    return {0, tokens}
end
