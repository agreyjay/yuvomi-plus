// The server resolves shared rooms and recurrence for all five preview weeks.
export function schedule(data, day) {
  const zones = new Map(data.zones.map(zone => [zone.id, zone]))
  const rooms = new Map(data.rooms.map(room => [room.id, room]))
  const tasks = new Map(data.rooms.flatMap(room => room.tasks.map(task => [task.id, task])))
  const completed = new Map(data.log.filter(e => e.day === day).map(e => [e.task, e]))
  return data.due[day].map(row => ({
    z: zones.get(row.zone),
    r: rooms.get(row.room),
    t: tasks.get(row.task),
    done: completed.get(row.task)
  }))
}
