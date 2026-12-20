package cz.happytime.app

import android.app.Application
import cz.happytime.app.data.ApiFactory
import cz.happytime.app.data.Prefs
import cz.happytime.app.data.Repository

/** Jednoduchý service locator; stačí pro MVP. */
class HappyTimeApp : Application() {
    lateinit var prefs: Prefs
        private set
    lateinit var repository: Repository
        private set

    override fun onCreate() {
        super.onCreate()
        prefs = Prefs(this)
        repository = Repository(ApiFactory.create { prefs.token }, prefs)
    }
}
