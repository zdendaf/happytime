package cz.happytime.app

import android.app.Application
import cz.happytime.app.data.ApiFactory
import cz.happytime.app.data.Prefs
import cz.happytime.app.data.Repository
import cz.happytime.app.party.PartyJoinController
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob

/** Jednoduchý service locator; stačí pro MVP. */
class HappyTimeApp : Application() {
    lateinit var prefs: Prefs
        private set
    lateinit var repository: Repository
        private set

    /** Stav připojení k partě (SPEC-2.2.md): přežije přechod mezi obrazovkami. */
    lateinit var partyJoin: PartyJoinController
        private set

    override fun onCreate() {
        super.onCreate()
        prefs = Prefs(this)
        repository = Repository(ApiFactory.create { prefs.token }, prefs)
        partyJoin = PartyJoinController(repository, CoroutineScope(SupervisorJob() + Dispatchers.Main))
    }
}
