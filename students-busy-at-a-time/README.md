# Students Busy at a Time

Easy · Arrays · +1 XP · Go

Tags: Arrays, Intervals

Student `i` did homework from `startTime[i]` to `endTime[i]`, both included. Return how many students were doing homework at `queryTime`.

### Example 1

```
Input: startTime = [1,2,3], endTime = [3,2,7], queryTime = 4
Output: 1
```

### Example 2

```
Input: startTime = [4], endTime = [4], queryTime = 4
Output: 1
```

### Example 3

```
Input: startTime = [4], endTime = [4], queryTime = 5
Output: 0
```

### Constraints

- `1 <= startTime.length == endTime.length <= 100`
- `1 <= startTime[i] <= endTime[i] <= 1000`
- `1 <= queryTime <= 1000`

## Examples

### Example 1

```
startTime = [1,2,3]
endTime = [3,2,7]
queryTime = 4
```

Expected: `1`

### Example 2

```
startTime = [4]
endTime = [4]
queryTime = 4
```

Expected: `1`

### Example 3

```
startTime = [4]
endTime = [4]
queryTime = 5
```

Expected: `0`

## Hints you've opened

1. Each student is an interval.

2. Both ends are inclusive.

3. Count the intervals with `start <= queryTime <= end`.

---

Edit `solution.go`, then run `thp test` to check the examples and `thp submit` when it passes.
On the site: http://localhost:3000/algorithms/students-busy-at-a-time
