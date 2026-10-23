import { randomUuid } from '../../shared/uuid'
import { ApiError, errorMessage } from '../../shared/http'
import { copyGraph, validatePlan } from './project-gantt'
import { graphPayload } from './project-gantt-api'
import type { PlanGraph, ProjectGanttPlan, SaveProjectGantt } from './project-gantt-api'

export interface PlanSaveState {
  dirty: boolean
  saving: boolean
  blocked: boolean
  error: string
}
export class PlanSaveQueue {
  private planId: string | null
  private revision: number
  private generation = 0
  private graph: PlanGraph
  private pending: { input: SaveProjectGantt; generation: number } | null = null
  private running: Promise<boolean> | null = null
  private disposed = false
  state: PlanSaveState = { dirty: false, saving: false, blocked: false, error: '' }

  constructor(
    plan: ProjectGanttPlan,
    private save: (input: SaveProjectGantt) => Promise<ProjectGanttPlan>,
    private applied: (plan: ProjectGanttPlan) => void,
    private changed: (state: PlanSaveState) => void,
    private makeKey = () => randomUuid(),
  ) {
    this.planId = plan.id
    this.revision = plan.revision
    this.graph = copyGraph(plan)
  }

  private notify() {
    if (!this.disposed) this.changed({ ...this.state })
  }
  update(graph: PlanGraph) {
    this.graph = copyGraph(graph)
    this.generation++
    this.state.dirty = true
    if (!this.state.blocked) this.state.error = ''
    this.notify()
  }
  dispose() {
    this.disposed = true
  }
  flush(): Promise<boolean> {
    if (this.running) return this.running
    this.running = this.perform().finally(() => {
      this.running = null
    })
    return this.running
  }
  private async perform(): Promise<boolean> {
    if (this.disposed || this.state.blocked) return false
    while (this.state.dirty && !this.disposed) {
      const validation = validatePlan(this.pending?.input || this.graph)
      if (validation) {
        this.state.error = validation
        this.state.saving = false
        this.notify()
        return false
      }
      const request = this.pending || {
        input: {
          ...graphPayload(this.graph),
          planId: this.planId,
          revision: this.revision,
          requestKey: this.makeKey(),
        },
        generation: this.generation,
      }
      this.state.saving = true
      this.state.error = ''
      this.notify()
      try {
        const plan = await this.save(request.input)
        if (this.disposed) return false
        this.planId = plan.id
        this.revision = plan.revision
        this.pending = null
        if (request.generation === this.generation) {
          this.state.dirty = false
          this.graph = copyGraph(plan)
          this.applied(plan)
        }
      } catch (cause) {
        if (this.disposed) return false
        const status = cause instanceof ApiError ? cause.status : 0
        this.pending = status && status < 500 && status !== 408 ? null : request
        this.state.blocked = [401, 403, 404, 409].includes(status)
        this.state.error = errorMessage(cause)
        this.state.saving = false
        this.notify()
        return false
      }
    }
    this.state.saving = false
    this.notify()
    return !this.state.dirty
  }
}
